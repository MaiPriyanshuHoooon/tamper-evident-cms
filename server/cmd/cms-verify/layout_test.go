package main

// F8.7 (FR-VER-01, ADR-028): a ZIP file is taken only as the system writes it. Programs that unpack a ZIP do not
// all read it the same way, so anything the check does not see could be what a court is shown.

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

// zipOf is a ZIP file made by make.
func zipOf(t *testing.T, make func(w *zip.Writer)) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	make(w)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func put(t *testing.T, w *zip.Writer, h *zip.FileHeader, body []byte) {
	t.Helper()
	f, err := w.CreateHeader(h)
	if err == nil && len(body) > 0 {
		_, err = f.Write(body)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// entryBytes is one file as it lies in a ZIP, without any list of files.
func entryBytes(t *testing.T, name, body string) []byte {
	t.Helper()
	z := zipOf(t, func(w *zip.Writer) { put(t, w, &zip.FileHeader{Name: name, Method: zip.Deflate}, []byte(body)) })
	return z[:binary.LittleEndian.Uint32(z[len(z)-6:])]
}

func TestVerify_AZipThatIsNotAsTheSystemWritesItFails_FR_VER_01(t *testing.T) {
	t.Parallel()
	x := export(t)
	honest, err := os.ReadFile(x.f.Zip(t))
	if err != nil {
		t.Fatal(err)
	}
	const false_ = "Custody timeline of case 318/2026\nNothing happened.\n"
	// all writes the package's files, change may alter one entry.
	all := func(w *zip.Writer, change func(*zip.FileHeader)) {
		for _, name := range x.f.Names("") {
			h := &zip.FileHeader{Name: name, Method: zip.Deflate}
			if change != nil {
				change(h)
			}
			put(t, w, h, x.f[name])
		}
	}
	// A second file that only a program reading from the front would find.
	hidden := entryBytes(t, "timeline.txt", false_)
	directory := binary.LittleEndian.Uint32(honest[len(honest)-6:])
	spliced := append(append(append([]byte{}, honest[:directory]...), hidden...), honest[directory:]...)
	binary.LittleEndian.PutUint32(spliced[len(spliced)-6:], directory+uint32(len(hidden)))

	renamed := bytes.Replace(honest, []byte("timeline.txt"), []byte("timelinE.txt"), 1) // the local header only

	unicodePath := func(h *zip.FileHeader) {
		if h.Name != "incidents.txt" {
			return
		}
		other := "timeline.txt"
		field := binary.LittleEndian.AppendUint16(nil, 0x7075)
		field = binary.LittleEndian.AppendUint16(field, uint16(5+len(other)))
		field = binary.LittleEndian.AppendUint32(append(field, 1), crc32.ChecksumIEEE([]byte(h.Name)))
		h.Extra = append(field, other...)
	}

	for what, raw := range map[string][]byte{
		"a second file not in the list":   spliced,
		"a file in front of the first":    append(entryBytes(t, "timeline.txt", false_), honest...),
		"data behind the end":             append(append([]byte{}, honest...), "more"...),
		"another name in front of data":   renamed,
		"a comment on the ZIP":            zipOf(t, func(w *zip.Writer) { all(w, nil); w.SetComment("The timeline is wrong.") }),
		"a comment on a file":             zipOf(t, func(w *zip.Writer) { all(w, func(h *zip.FileHeader) { h.Comment = "see other" }) }),
		"a field that names another file": zipOf(t, func(w *zip.Writer) { all(w, unicodePath) }),
		"an empty folder entry": zipOf(t, func(w *zip.Writer) {
			all(w, nil)
			put(t, w, &zip.FileHeader{Name: "extra/"}, nil)
		}),
		"a folder entry with content": zipOf(t, func(w *zip.Writer) {
			all(w, nil)
			f, err := w.CreateRaw(&zip.FileHeader{Name: "files/", CompressedSize64: uint64(len(false_)),
				UncompressedSize64: uint64(len(false_)), CRC32: crc32.ChecksumIEEE([]byte(false_))})
			if err != nil {
				t.Fatal(err)
			}
			f.Write([]byte(false_))
		}),
		"packed again by another program": zipOf(t, func(w *zip.Writer) {
			all(w, func(h *zip.FileHeader) { h.Modified = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) })
		}),
		"stored, not compressed": zipOf(t, func(w *zip.Writer) { all(w, func(h *zip.FileHeader) { h.Method = zip.Store }) }),
		"bytes hidden after the end of a compressed file": zipOf(t, func(w *zip.Writer) {
			for _, name := range x.f.Names("") {
				var c bytes.Buffer
				d, _ := flate.NewWriter(&c, flate.DefaultCompression)
				d.Write(x.f[name])
				d.Close()
				if name == "incidents.txt" {
					c.Write(hidden)
				}
				f, err := w.CreateRaw(&zip.FileHeader{Name: name, Method: zip.Deflate, Flags: 0x8, CreatorVersion: 20,
					ReaderVersion: 20, CompressedSize64: uint64(c.Len()), UncompressedSize64: uint64(len(x.f[name])),
					CRC32: crc32.ChecksumIEEE(x.f[name])})
				if err != nil {
					t.Fatal(err)
				}
				f.Write(c.Bytes())
			}
		}),
	} {
		path := filepath.Join(t.TempDir(), "package.zip")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		code, out := x.check(path)
		failed(t, code, out, what, "exactly as you received it")
	}

	// The same files zipped by the system's own writer are taken.
	code, out := x.check(x.f.Zip(t))
	passed(t, code, out, "the system's own layout")
}

func TestVerify_NamesThatDifferOnlyInCaseFail_FR_VER_01(t *testing.T) {
	t.Parallel()
	x := export(t)
	x.fails(t, "two names that one computer would take for one", func(f courttest.Files) {
		f["Timeline.txt"] = []byte("another")
	}, "only in case")
}

// A report over 4 GiB has other sizes in the ZIP; the export's own form of them is taken.
func TestLayout_AZipWithAFileOver4GiBIsTaken_FR_VER_01(t *testing.T) {
	if testing.Short() {
		t.Skip("writes and reads more than 4 GiB of zeros")
	}
	t.Parallel()
	path := filepath.Join(t.TempDir(), "large.zip")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	f, err := w.Create("files/large")
	if err == nil {
		_, err = io.CopyN(f, zeros{}, 1<<32+10)
	}
	if err == nil {
		f, err = w.Create("files/small") // its place lies behind a large one
	}
	if err == nil {
		_, err = f.Write([]byte("x"))
	}
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	p, err := open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	if len(p.faults) != 0 || len(p.files) != 2 {
		t.Errorf("faults %v, %d files", p.faults, len(p.files))
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }
