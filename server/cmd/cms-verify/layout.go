package main

// Programs that unpack a ZIP file do not all read it the same way: some follow the list of files at its end, some
// read it from the front, some take a name from an extra field. So only the layout that the export itself makes is
// taken, and nothing can be in the file that this check did not read.

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
)

// asWritten tells whether the ZIP file is, byte for byte, what the export's writer makes of the names and
// compressed contents that its list of files gives: no other data in front, between or behind, no comment, no
// extra field, no folder entry, and each file's own header agreeing with the list. Each file is compressed data
// with nothing behind it, and unpacks to the size and CRC that are listed.
func asWritten(z *zip.Reader, file io.ReaderAt, size int64) error {
	same := &compared{file: io.NewSectionReader(file, 0, size)}
	w := zip.NewWriter(same)
	for _, f := range z.File {
		if err := rewrite(w, f); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	if same.done != size {
		return errors.New("there is data behind its end")
	}
	return nil
}

// rewrite writes one file of the package again, as the export's writer (zip.Writer.Create) does.
func rewrite(w *zip.Writer, f *zip.File) error {
	switch {
	case len(f.Name) > 0 && f.Name[len(f.Name)-1] == '/':
		return errors.New("a folder entry")
	case f.Method != zip.Deflate:
		return errors.New("not compressed as the system compresses")
	case f.UncompressedSize64 > maxReport || f.CompressedSize64 > math.MaxInt64:
		return errors.New("too large for a part of a package")
	}
	if err := unpacks(f); err != nil {
		return err
	}
	h := &zip.FileHeader{Name: f.Name, Method: zip.Deflate, Flags: 0x8, CreatorVersion: 20, ReaderVersion: 20,
		CRC32: f.CRC32, CompressedSize64: f.CompressedSize64, UncompressedSize64: f.UncompressedSize64}
	out, err := w.CreateRaw(h)
	if err != nil {
		return err
	}
	if h.CompressedSize64 > math.MaxUint32 || h.UncompressedSize64 > math.MaxUint32 {
		h.ReaderVersion = 45 // Create raises it after the file's own header is written
	}
	raw, err := f.OpenRaw()
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, raw); err != nil {
		return err
	}
	return w.Flush()
}

// unpacks checks that the compressed data ends where its size says, so that nothing can lie hidden behind it.
func unpacks(f *zip.File) error {
	raw, err := f.OpenRaw()
	if err != nil {
		return err
	}
	in := &counted{r: bufio.NewReader(raw)}
	sum := crc32.NewIEEE()
	n, err := io.Copy(sum, io.LimitReader(flate.NewReader(in), int64(f.UncompressedSize64)+1))
	switch {
	case err != nil:
		return fmt.Errorf("it cannot be unpacked: %w", err)
	case uint64(n) != f.UncompressedSize64 || sum.Sum32() != f.CRC32:
		return errors.New("it does not unpack to what the list of files says")
	case uint64(in.n) != f.CompressedSize64:
		return errors.New("there is data behind the end of its content")
	}
	return nil
}

// counted counts what is taken from r. It gives flate single bytes, so that flate reads no further than it needs.
type counted struct {
	r *bufio.Reader
	n int64
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *counted) ReadByte() (byte, error) {
	b, err := c.r.ReadByte()
	if err == nil {
		c.n++
	}
	return b, err
}

var errDiffers = errors.New("its headers are not those of the system")

// compared takes what is written and holds it against the file.
type compared struct {
	file io.Reader
	done int64
	buf  []byte
}

func (c *compared) Write(p []byte) (int, error) {
	if len(p) > len(c.buf) {
		c.buf = make([]byte, len(p))
	}
	if _, err := io.ReadFull(c.file, c.buf[:len(p)]); err != nil || !bytes.Equal(c.buf[:len(p)], p) {
		return 0, errDiffers
	}
	c.done += int64(len(p))
	return len(p), nil
}
