package dblog

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
)

// The shape of PostgreSQL 16's csvlog, and of the body of POST /dblog, which the
// Auditor reads.
const (
	Columns = 26 // of one log record
	// ReportMark is the first of the two fields of a row in which the forwarder
	// says what is wrong with the log. No log record has two fields.
	ReportMark = "cms-dblog-report"
	// CutMark is a last field added to a record of which a part was too long to send.
	CutMark = "cut"

	colDetail, colHint, colInternalQuery, colContext = 14, 15, 16, 18
	colMessage, colQuery                             = 13, 19

	// What is read of one field. A statement may be 1 GiB long; it is not held.
	textMax, fieldMax = 1 << 20, 4 << 10
)

var (
	errEnd     = errors.New("dblog: no further record")
	errPartial = errors.New("dblog: the record is not complete")
	errBad     = errors.New("dblog: not a log record")
)

type record struct {
	fields [][]byte
	count  int  // fields seen; those past the Columns-th are not kept
	cut    bool // a field was longer than is read
}

// readRecord reads one CSV record and the number of bytes it took. It is strict:
// a quote where PostgreSQL never writes one is errBad, so that a record that was
// cut off cannot swallow the records after it.
func readRecord(r *bufio.Reader) (rec record, n int64, err error) {
	var field []byte
	var quoted, started bool
	max := func() int {
		if rec.count == colMessage || rec.count == colQuery {
			return textMax
		}
		return fieldMax
	}
	add := func(c byte) {
		if len(field) < max() {
			field = append(field, c)
		} else {
			rec.cut = true
		}
	}
	next := func() (byte, error) {
		c, err := r.ReadByte()
		if err == nil {
			n++
		} else if errors.Is(err, io.EOF) {
			err = errPartial
			if n == 0 {
				err = errEnd
			}
		}
		return c, err
	}
	end := func() {
		if rec.count < Columns {
			rec.fields = append(rec.fields, field)
		}
		rec.count++
		field, quoted, started = nil, false, false
	}
	for {
		c, err := next()
		if err != nil {
			return rec, n, err
		}
		switch {
		case !started && c == '"':
			quoted, started = true, true
		case quoted && c == '"':
			if c, err = next(); err != nil {
				return rec, n, err
			}
			if c == '\r' {
				if c, err = next(); err != nil {
					return rec, n, err
				}
				if c != '\n' {
					return rec, n, errBad
				}
			}
			switch c {
			case '"':
				add(c)
			case ',':
				end()
			case '\n':
				end()
				return rec, n, nil
			default:
				return rec, n, errBad
			}
		case quoted:
			add(c)
		case c == ',':
			end()
		case c == '\n':
			field = bytes.TrimSuffix(field, []byte("\r"))
			end()
			return rec, n, nil
		case c == '"':
			return rec, n, errBad
		default:
			started = true
			add(c)
		}
	}
}

// encode writes the record for the Auditor, without the columns that can hold the
// values of a row.
func (rec record) encode(b *bytes.Buffer) {
	for i, f := range rec.fields {
		switch i {
		case colDetail, colHint, colInternalQuery, colContext:
			f = nil
		}
		if i > 0 {
			b.WriteByte(',')
		}
		writeField(b, string(f))
	}
	if rec.cut {
		b.WriteByte(',')
		writeField(b, CutMark)
	}
	b.WriteByte('\n')
}

func writeField(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	b.WriteString(strings.ReplaceAll(s, `"`, `""`))
	b.WriteByte('"')
}

// startsRecord tells whether a line begins as a log record does, with its time.
func startsRecord(line []byte) bool {
	const shape = "0000-00-00 00:00:00"
	if len(line) < len(shape) {
		return false
	}
	for i := range shape {
		if digit := line[i] >= '0' && line[i] <= '9'; shape[i] == '0' && !digit || shape[i] != '0' && line[i] != shape[i] {
			return false
		}
	}
	return true
}

// resume is where to read on after bytes that are no record: the next line that
// begins as a record does, or else the end of the last whole line.
func resume(r io.ReaderAt, from, size int64) (int64, error) {
	br := bufio.NewReader(io.NewSectionReader(r, from, size-from))
	pos, whole, lineStart := from, from, false // the line at from is the bad one
	for {
		line, err := br.ReadSlice('\n')
		if lineStart && startsRecord(line) {
			return pos, nil
		}
		pos += int64(len(line))
		lineStart = err == nil
		switch {
		case err == nil:
			whole = pos
		case errors.Is(err, io.EOF):
			if whole == from {
				return size, nil
			}
			return whole, nil
		case !errors.Is(err, bufio.ErrBufferFull):
			return 0, err
		}
	}
}
