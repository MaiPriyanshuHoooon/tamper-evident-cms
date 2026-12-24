package storage_test

// FR-ITEM-03: application/octet-stream says nothing about a file. A row that is there may say the type that put-back
// read from the first bytes, while the signing program sends the same file with no type of its own, and the other way
// round. The fingerprint proves the content.

import (
	"context"
	"strings"
	"testing"
)

func TestPut_SameBytesWithNoTypeStatedOnOneSideAreTheSameFile_FR_ITEM_03(t *testing.T) {
	for name, types := range map[string][2]string{
		"no type, sent again": {"application/pdf", "application/octet-stream"},
		"no type, kept":       {"application/octet-stream", "application/pdf"},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _ := newStore(t)
			ctx := context.Background()
			if _, err := s.Put(ctx, strings.NewReader("abc"), types[0], 1<<20, t0); err != nil {
				t.Fatal(err)
			}
			f, err := s.Put(ctx, strings.NewReader("abc"), types[1], 1<<20, t0)
			if err != nil {
				t.Fatalf("the second Put: %v", err)
			}
			if f.MediaType != types[0] {
				t.Errorf("media type %q, want that of the row, %q", f.MediaType, types[0])
			}
		})
	}
}
