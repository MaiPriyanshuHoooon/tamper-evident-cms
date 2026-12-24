package auditor

// The access gateway's recordings (FR-GW-01, ADR-038): sent by "cms-server gatewaylog" over an address of their
// own, kept add-only, and watched for silence, for a missing number and for a session that never ends.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/dblog"
)

const (
	// A recording still open this long after it first arrived is alerted: a recorder that was stopped leaves
	// its session open for ever, and nothing else shows that.
	unendedAfter = 24 * time.Hour
	maxOffset    = 1 << 40 // of one file of a recording
)

var recordingName = regexp.MustCompile(`^[0-9]{1,13}-[0-9A-Z]{6}$`)

// Gateway serves POST /gateway, the recordings of the access gateway. It must be served with ServerTLS of the
// gateway's certificate, on an address of its own: the gateway can send recordings and nothing else.
func (a *Auditor) Gateway() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /gateway", a.postGateway)
	return mux
}

func (a *Auditor) postGateway(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, "a client certificate is required", http.StatusForbidden)
		return
	}
	var m dblog.Recording
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLogBytes)).Decode(&m); err != nil {
		log.Print("auditor: a message of the gateway could not be read") // err can quote the recording
		http.Error(w, "the recording could not be read", http.StatusBadRequest)
		return
	}
	if err := a.takeRecording(r.Context(), m); err != nil {
		log.Print(err)
		http.Error(w, "the recording could not be stored", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// takeRecording stores one message and its alerts in one transaction.
func (a *Auditor) takeRecording(ctx context.Context, m dblog.Recording) error {
	tx, err := a.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("auditor: take a recording: %w", err)
	}
	defer tx.Rollback() // no effect after Commit
	if err := lock(ctx, tx, lockLog); err != nil {
		return fmt.Errorf("auditor: take a recording: %w", err)
	}
	var said []string
	say := func(reason string) error {
		fresh, err := a.logAlert(ctx, tx, reason)
		if fresh {
			said = append(said, reason)
		}
		return err
	}
	for _, report := range m.Reports {
		if err := say("the gateway reports: " + clean(report, 500)); err != nil {
			return err
		}
	}
	for _, p := range m.Parts {
		if err := a.takePart(ctx, tx, p, say); err != nil {
			return fmt.Errorf("auditor: take a recording: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("auditor: take a recording: %w", err)
	}
	a.alerted(said)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.gatewaySeen = a.now()
	return nil
}

func (a *Auditor) takePart(ctx context.Context, tx *sql.Tx, p dblog.Part, say func(string) error) error {
	whole := p.File == "" && p.Ended && p.Offset == 0 && len(p.Data) == 0
	if !recordingName.MatchString(p.Session) ||
		!whole && (p.Ended || !slices.Contains(dblog.RecordingFiles, p.File) || p.Offset < 0 || p.Offset > maxOffset) {
		sum := sha256.Sum256([]byte(p.Session + "\x00" + p.File))
		return say(fmt.Sprintf("the gateway sent a part that is not of a recording (mark %x)", sum[:8]))
	}
	number, err := strconv.ParseInt(p.Session[strings.IndexByte(p.Session, '-')+1:], 36, 64)
	if err != nil {
		return err
	}
	var known, ended bool
	var other sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT
		EXISTS (SELECT 1 FROM public.gateway_parts WHERE session = $1),
		EXISTS (SELECT 1 FROM public.gateway_parts WHERE session = $1 AND ended),
		(SELECT session FROM public.gateway_parts WHERE file = 'log' AND at = 0 AND number = $2 AND session <> $1
			ORDER BY id LIMIT 1)`, p.Session, number).Scan(&known, &ended, &other); err != nil {
		return err
	}
	if !known && other.Valid {
		if err := say(fmt.Sprintf("the gateway's recording number %d was used again: %s after %s", number, p.Session, other.String)); err != nil {
			return err
		}
	}
	data, at := p.Data, p.Offset
	if !p.Ended {
		var have int64
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(at + length(data)), 0) FROM public.gateway_parts
			WHERE session = $1 AND file = $2`, p.Session, p.File).Scan(&have); err != nil {
			return err
		}
		if at < have { // sent again: it must be what is kept
			n := min(int64(len(data)), have-at)
			same, err := keptAs(ctx, tx, p.Session, p.File, at, data[:n])
			if err != nil {
				return err
			}
			if !same {
				return say(fmt.Sprintf("the gateway sent other bytes than those kept, for %s of the recording %s; those kept stay",
					p.File, p.Session))
			}
			data, at = data[n:], at+n
		}
		if len(data) == 0 && known {
			return nil
		}
		if at > have {
			if err := say(fmt.Sprintf("bytes %d to %d of %s of the recording %s have not arrived", have, at, p.File, p.Session)); err != nil {
				return err
			}
		}
		if ended {
			if err := say("bytes arrived after the end of the recording " + p.Session); err != nil {
				return err
			}
		}
	} else if ended {
		return nil
	}
	if data == nil {
		data = []byte{}
	}
	sum := sha256.Sum256(data)
	_, err = tx.ExecContext(ctx, `INSERT INTO public.gateway_parts (received_at, session, number, file, at, data, sha256, ended)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, a.now().UTC(), p.Session, number, p.File, at, data, sum[:], p.Ended)
	return err
}

// keptAs tells whether the bytes kept from at on are those given.
func keptAs(ctx context.Context, tx *sql.Tx, session, file string, at int64, data []byte) (bool, error) {
	same := true
	rows, err := tx.QueryContext(ctx, `SELECT at, data FROM public.gateway_parts
		WHERE session = $1 AND file = $2 AND at < $3 AND at + length(data) > $4 ORDER BY at`,
		session, file, at+int64(len(data)), at)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var from int64
		var kept []byte
		if err := rows.Scan(&from, &kept); err != nil {
			return false, err
		}
		lo, hi := max(from, at), min(from+int64(len(kept)), at+int64(len(data)))
		same = same && bytes.Equal(kept[lo-from:hi-from], data[lo-at:hi-at])
	}
	return same, rows.Err()
}

// CheckGateway alerts, by the Auditor's clock, when the gateway has sent nothing for 60 seconds, when a
// recording with a lower number than one here has not arrived, and when a recording has not ended for a day.
//
// limit: the time of the last message is in memory; after a restart the 60 seconds count from the start.
func (a *Auditor) CheckGateway(ctx context.Context) error {
	now := a.now()
	a.mu.Lock()
	seen := a.gatewaySeen
	a.mu.Unlock()
	if seen.Before(a.started) {
		seen = a.started
	}
	var reasons []string
	if now.Sub(seen) > silentAfter {
		var last int64
		if err := a.conn.QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM public.gateway_parts`).Scan(&last); err != nil {
			return fmt.Errorf("auditor: read the recordings: %w", err)
		}
		reasons = append(reasons, fmt.Sprintf("the gateway is silent: nothing has arrived from it for one minute (after part %d)", last))
	}
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var reason string
		if err := rows.Scan(&reason); err != nil {
			return err
		}
		reasons = append(reasons, reason)
		return nil
	}, `SELECT DISTINCT 'the gateway''s recording number ' || (p.number - 1) || ' has not arrived'
			FROM public.gateway_parts p WHERE p.file = 'log' AND p.at = 0 AND p.number > 1 AND p.received_at < $1
			AND NOT EXISTS (SELECT 1 FROM public.gateway_parts q WHERE q.file = 'log' AND q.at = 0 AND q.number = p.number - 1)
		UNION ALL
		SELECT 'the recording ' || p.session || ' has not ended after 24 hours'
			FROM public.gateway_parts p WHERE p.file = 'log' AND p.at = 0 AND p.received_at < $2
			AND NOT EXISTS (SELECT 1 FROM public.gateway_parts q WHERE q.ended AND q.session = p.session)`,
		now.Add(-silentAfter).UTC(), now.Add(-unendedAfter).UTC())
	if err != nil {
		return fmt.Errorf("auditor: read the recordings: %w", err)
	}
	for _, reason := range reasons {
		fresh, err := a.logAlert(ctx, a.conn, reason)
		if err != nil {
			return err
		}
		if fresh {
			a.alerted([]string{reason})
		}
	}
	return nil
}

// RecordedSession is one recording that the Auditor holds.
type RecordedSession struct {
	Session string
	Number  int64
	Who     string // the administrator's gateway account, as sudo wrote it
	Ended   bool
}

// ExportRecordings writes the recordings into the new folder dir, one folder for each session, so that
// "sudoreplay -d dir <session>" replays one. Every part is checked against its fingerprint.
func (a *Auditor) ExportRecordings(ctx context.Context, dir string) ([]RecordedSession, error) {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, fmt.Errorf("auditor: the folder for the recordings must be a new one: %w", err)
	}
	var out []RecordedSession
	err := each(ctx, a.conn, func(rows *sql.Rows) error {
		var s RecordedSession
		var head []byte
		if err := rows.Scan(&s.Session, &s.Number, &head, &s.Ended); err != nil {
			return err
		}
		if fields := strings.SplitN(string(head), ":", 3); len(fields) == 3 {
			s.Who = fields[1]
		}
		out = append(out, s)
		return nil
	}, `SELECT p.session, p.number, substring(p.data from 1 for 200),
			EXISTS (SELECT 1 FROM public.gateway_parts q WHERE q.ended AND q.session = p.session)
		FROM public.gateway_parts p WHERE p.file = 'log' AND p.at = 0 ORDER BY p.id`)
	if err != nil {
		return nil, fmt.Errorf("auditor: read the recordings: %w", err)
	}
	for _, s := range out {
		if err := a.exportSession(ctx, filepath.Join(dir, s.Session), s); err != nil {
			return nil, fmt.Errorf("auditor: export the recording %s: %w", s.Session, err)
		}
	}
	return out, nil
}

func (a *Auditor) exportSession(ctx context.Context, dir string, s RecordedSession) (err error) {
	if !recordingName.MatchString(s.Session) {
		return errors.New("not the name of a recording")
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	files := map[string]*os.File{}
	defer func() {
		for _, f := range files {
			err = errors.Join(err, f.Close())
		}
	}()
	err = each(ctx, a.conn, func(rows *sql.Rows) error {
		var name string
		var at int64
		var data, sum []byte
		if err := rows.Scan(&name, &at, &data, &sum); err != nil {
			return err
		}
		if !slices.Contains(dblog.RecordingFiles, name) {
			return errors.New("not a file of a recording")
		}
		if got := sha256.Sum256(data); !bytes.Equal(got[:], sum) {
			return fmt.Errorf("the bytes of %s at %d do not fit their fingerprint", name, at)
		}
		if files[name] == nil {
			f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			files[name] = f
		}
		_, err := files[name].WriteAt(data, at)
		return err
	}, `SELECT file, at, data, sha256 FROM public.gateway_parts WHERE session = $1 AND NOT ended ORDER BY file, at, id`, s.Session)
	if err != nil {
		return err
	}
	// As sudo leaves it: a timing file without write permission is that of an ended session.
	if t := files["timing"]; t != nil && s.Ended {
		return t.Chmod(0o400)
	}
	return nil
}
