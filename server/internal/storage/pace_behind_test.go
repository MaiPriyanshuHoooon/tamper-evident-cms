package storage_test

// The pace of a background run (SDS §5.4): time in which a run read nothing is not saved up for later.

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

func TestPace_UnusedTimeIsNotSavedUp(t *testing.T) {
	const rate = 50 << 20 // bytes a second
	pace := storage.NewPace(context.Background())
	time.Sleep(600 * time.Millisecond) // a slow listing or a slow file, say
	data := bytes.NewReader(make([]byte, 25<<20))
	start := time.Now()
	if _, err := io.CopyBuffer(io.Discard, pace.Reader(data), make([]byte, 1<<20)); err != nil {
		t.Fatal(err)
	}
	// The last piece is read as soon as its turn comes, so one piece less than the whole.
	if least := 24 * (1 << 20) * time.Second / rate; time.Since(start) < least-10*time.Millisecond {
		t.Errorf("25 MiB read in %v after a pause, want at least %v", time.Since(start), least)
	}
}
