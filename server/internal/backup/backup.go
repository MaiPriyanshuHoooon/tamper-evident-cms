// Package backup is the encrypted form of a database backup (FR-ADM-03, SDS §2.7, ADR-024): HPKE (RFC 9180,
// base mode, DHKEM(X25519, HKDF-SHA256), HKDF-SHA256, AES-256-GCM), one context for the whole file.
//
//	magic "CMSBACKUP1\n" | length of name, 2 bytes | name | encapsulated key, 32 bytes |
//	records, each: length of the ciphertext, 4 bytes | ciphertext
//
// Numbers are big endian. The HPKE info is magic, length and name. The additional data of a record is one byte,
// 1 for the last and else 0. Every record but the last holds chunk bytes of the dump. The server that makes a
// backup holds only the public key.
package backup

import (
	"bufio"
	"crypto/ecdh"
	"crypto/hpke"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	magic   = "CMSBACKUP1\n"
	chunk   = 64 << 10
	tagSize = 16
	encSize = 32
)

func header(name string) []byte {
	b := binary.BigEndian.AppendUint16([]byte(magic), uint16(len(name)))
	return append(b, name...)
}

// Writer encrypts what is written to it. The backup is complete, and can be opened, only after Close.
type Writer struct {
	w      io.Writer
	sender *hpke.Sender
	held   []byte // not yet sealed: it may be the last record
}

// NewWriter writes the head of a backup that bears name and can be opened with the private key of public.
func NewWriter(w io.Writer, public *ecdh.PublicKey, name string) (*Writer, error) {
	key, err := hpke.NewDHKEMPublicKey(public)
	if err != nil {
		return nil, err
	}
	head := header(name)
	enc, sender, err := hpke.NewSender(key, hpke.HKDFSHA256(), hpke.AES256GCM(), head)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(append(head, enc...)); err != nil {
		return nil, err
	}
	return &Writer{w: w, sender: sender, held: make([]byte, 0, chunk)}, nil
}

func (w *Writer) Write(p []byte) (n int, err error) {
	for len(p) > 0 {
		if len(w.held) == chunk { // more follows, so this one is not the last
			if err := w.seal(0); err != nil {
				return n, err
			}
		}
		k := copy(w.held[len(w.held):chunk], p)
		w.held, p, n = w.held[:len(w.held)+k], p[k:], n+k
	}
	return n, nil
}

// Close writes the last record. Call it only when everything was written.
func (w *Writer) Close() error { return w.seal(1) }

func (w *Writer) seal(last byte) error {
	sealed, err := w.sender.Seal([]byte{last}, w.held)
	if err != nil {
		return err
	}
	w.held = w.held[:0]
	if _, err := w.w.Write(binary.BigEndian.AppendUint32(nil, uint32(len(sealed)))); err != nil {
		return err
	}
	_, err = w.w.Write(sealed)
	return err
}

// Open writes to out what the backup in r holds. name is the name of the file that r reads: a backup under
// another name is refused. out has the whole dump only when Open returns no error.
func Open(out io.Writer, r io.Reader, private *ecdh.PrivateKey, name string) error {
	key, err := hpke.NewDHKEMPrivateKey(private)
	if err != nil {
		return err
	}
	in := bufio.NewReader(r)
	read := func(n int) ([]byte, error) {
		b := make([]byte, n)
		if _, err := io.ReadFull(in, b); err != nil {
			return nil, fmt.Errorf("the file ends too early: %w", err)
		}
		return b, nil
	}
	head := header(name)
	got, err := read(len(head))
	if err != nil {
		return err
	}
	if string(got) != string(head) {
		return errors.New("it is not a backup, or not the backup that was made under this file name")
	}
	enc, err := read(encSize)
	if err != nil {
		return err
	}
	recipient, err := hpke.NewRecipient(enc, key, hpke.HKDFSHA256(), hpke.AES256GCM(), head)
	if err != nil {
		return err
	}
	for {
		length, err := read(4)
		if err != nil {
			return err
		}
		n := binary.BigEndian.Uint32(length)
		if n < tagSize || n > chunk+tagSize {
			return errors.New("it is changed: a part has an impossible length")
		}
		sealed, err := read(int(n))
		if err != nil {
			return err
		}
		last := byte(0)
		if _, err := in.Peek(1); err == io.EOF {
			last = 1
		} else if err != nil {
			return err
		}
		plain, err := recipient.Open([]byte{last}, sealed)
		if err != nil || (last == 0 && len(plain) != chunk) {
			return errors.New("it is changed, cut or added to, or this is not its key")
		}
		if _, err := out.Write(plain); err != nil {
			return err
		}
		if last == 1 {
			return nil
		}
	}
}
