// Package dblog is the main server's side of the live alert (FR-ALR-02, SDS §6):
// it reads PostgreSQL's command log as it is written and sends every record to
// the Auditor server. It judges nothing; the Auditor does.
package dblog

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	batch    = 4 << 20 // records are sent in parts of about this size
	tailSize = 4 << 10 // the bytes before the place that show the file is the same one
	timeout  = time.Minute
)

// Forwarder sends one log directory to one Auditor.
type Forwarder struct {
	dir, placeFile, url string
	client              *http.Client
	files               map[string]*place // what has been read of each log file
}

// place is how far a log file has been stored by the Auditor.
type place struct {
	Offset int64  `json:"offset"`
	Tail   []byte `json:"tail"` // SHA-256 of the last bytes before Offset
	// Done: read to its end while a newer file existed, so the server writes no
	// more into it and it may be cleared away.
	Done bool `json:"done"`
}

// New returns a Forwarder for the *.csv files of logDir. placeFile remembers the
// reading place across restarts. tlsCfg comes from feed.ClientTLS.
func New(logDir, placeFile, auditorURL string, tlsCfg *tls.Config) (*Forwarder, error) {
	client, address, err := toAuditor(auditorURL, "dblog", tlsCfg)
	if err != nil {
		return nil, err
	}
	f := &Forwarder{dir: logDir, placeFile: placeFile, url: address, client: client, files: map[string]*place{}}
	// Without a stored place everything is read from the start; the Auditor keeps each record once.
	if err := load(placeFile, &f.files); err != nil {
		return nil, err
	}
	return f, nil
}

// toAuditor is the client that posts to one path of the Auditor, and that address.
func toAuditor(auditorURL, path string, tlsCfg *tls.Config) (*http.Client, string, error) {
	u, err := url.Parse(auditorURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, "", errors.New("dblog: the Auditor address must be https://host:port")
	}
	if tlsCfg == nil {
		return nil, "", errors.New("dblog: the TLS set-up is required")
	}
	return &http.Client{
		Timeout: timeout,
		// No Proxy: a proxy named in the environment must not see what is sent.
		Transport:     &http.Transport{TLSClientConfig: tlsCfg},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, u.JoinPath(path).String(), nil
}

// load reads the reading place. A missing file is an empty place.
func load(placeFile string, into any) error {
	raw, err := os.ReadFile(placeFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(raw, into)
	}
	if err != nil {
		return fmt.Errorf("dblog: the reading place: %w", err)
	}
	return nil
}

// Forward sends every complete new record. It returns nil when the Auditor has
// stored all of it. On an error the place has not moved past what the Auditor
// has not acknowledged.
func (f *Forwarder) Forward(ctx context.Context) error {
	entries, err := os.ReadDir(f.dir) // sorted by name: the names carry the date and time
	if err != nil {
		return fmt.Errorf("dblog: %w", err)
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".csv") {
			names = append(names, e.Name())
		}
	}
	var lost bytes.Buffer
	var gone []string
	for _, name := range slices.Sorted(maps.Keys(f.files)) {
		if _, there := slices.BinarySearch(names, name); !there {
			gone = append(gone, name)
			if p := f.files[name]; !p.Done {
				report(&lost, fmt.Sprintf("the log file %s was removed; it may have held records that were not read (read up to byte %d, mark %x)",
					name, p.Offset, p.Tail))
			}
		}
	}
	// A file is remembered as soon as it is seen, so that its removal is noticed
	// also when it was never read.
	for _, name := range names {
		if f.files[name] == nil {
			f.files[name] = &place{}
		}
	}
	if err := f.save(); err != nil {
		return err
	}
	if err := f.send(ctx, &lost); err != nil {
		return err
	}
	for _, name := range gone {
		delete(f.files, name)
	}
	if len(gone) > 0 {
		if err := f.save(); err != nil {
			return err
		}
	}
	for i, name := range names {
		if err := f.read(ctx, name, i < len(names)-1); err != nil {
			return err
		}
	}
	return nil
}

// read sends what is new in one file. newer tells that the server writes on in a later file.
func (f *Forwarder) read(ctx context.Context, name string, newer bool) error {
	file, err := os.Open(filepath.Join(f.dir, name))
	if err != nil {
		return fmt.Errorf("dblog: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("dblog: %w", err)
	}
	size, p := info.Size(), f.files[name]
	var out bytes.Buffer
	if p.Offset > 0 {
		same := size >= p.Offset
		if same {
			sum, err := tail(file, p.Offset)
			if err != nil {
				return err
			}
			same = bytes.Equal(sum, p.Tail)
		}
		if !same {
			report(&out, fmt.Sprintf("the log file %s was cut short or replaced after byte %d (mark %x)", name, p.Offset, p.Tail))
			if err := f.send(ctx, &out); err != nil {
				return err
			}
			*p = place{}
			if err := f.save(); err != nil {
				return err
			}
		}
	}

	pos := p.Offset
	// sent stores the place once the Auditor has acknowledged what led to it.
	sent := func() error {
		if err := f.send(ctx, &out); err != nil {
			return err
		}
		done := newer && pos == size
		if pos == p.Offset && done == p.Done {
			return nil
		}
		sum, err := tail(file, pos)
		if err != nil {
			return err
		}
		*p = place{Offset: pos, Tail: sum, Done: done}
		return f.save()
	}
	section := func() *bufio.Reader { return bufio.NewReader(io.NewSectionReader(file, pos, size-pos)) }
	r := section()
	for {
		rec, n, err := readRecord(r)
		bad := err == errBad || err == errPartial && newer
		switch {
		case err == nil && rec.count == Columns:
			rec.encode(&out)
			pos += n
		case err == errEnd || err == errPartial && !newer: // the rest is still being written
			return sent()
		case err == nil || bad:
			report(&out, fmt.Sprintf("bytes from byte %d of the log file %s are no log record", pos, name))
			if bad {
				next, err := resume(file, pos, size)
				if err != nil {
					return fmt.Errorf("dblog: %w", err)
				}
				pos = next
				r = section()
			} else {
				pos += n
			}
		default:
			return fmt.Errorf("dblog: read %s: %w", name, err)
		}
		if out.Len() >= batch {
			if err := sent(); err != nil {
				return err
			}
		}
	}
}

// tail is the SHA-256 of the last bytes before the offset.
func tail(r io.ReaderAt, offset int64) ([]byte, error) {
	from := max(0, offset-tailSize)
	b := make([]byte, offset-from)
	if _, err := r.ReadAt(b, from); err != nil {
		return nil, fmt.Errorf("dblog: %w", err)
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}

func report(b *bytes.Buffer, what string) {
	writeField(b, ReportMark)
	b.WriteByte(',')
	writeField(b, what)
	b.WriteByte('\n')
}

// send posts the rows, if any, and empties b when the Auditor has stored them.
func (f *Forwarder) send(ctx context.Context, b *bytes.Buffer) error {
	if b.Len() == 0 {
		return nil
	}
	if err := post(ctx, f.client, f.url, "text/csv", b.Bytes()); err != nil {
		return err
	}
	b.Reset()
	return nil
}

// post sends one request and returns nil when the Auditor has stored it.
func post(ctx context.Context, client *http.Client, url, contentType string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("dblog: %w", err)
	}
	req.Header.Set("Content-Type", contentType)
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("dblog: the Auditor: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("dblog: the Auditor answered %s", res.Status)
	}
	return nil
}

// save writes the reading place in one step: a crash leaves the old or the new one.
func (f *Forwarder) save() error { return save(f.placeFile, f.files) }

func save(placeFile string, v any) (err error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("dblog: the reading place: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(placeFile), ".place-*")
	if err != nil {
		return fmt.Errorf("dblog: the reading place: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(fmt.Errorf("dblog: the reading place: %w", err), os.Remove(tmp.Name()))
		}
	}()
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), placeFile)
}
