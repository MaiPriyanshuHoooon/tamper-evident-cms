package storage

import (
	"context"
	"io"
	"time"
)

const (
	// readRate is the most bytes that a background job reads in a second, so that the officers' work on the
	// storage is not hindered.
	// limit: 50 MiB a second reads about 1 TiB in six hours. A larger store needs a higher rate here.
	readRate  = 50 << 20
	readChunk = 1 << 20
)

// Pace holds all the reading of one background run to readRate. It stops the reading when its context ends.
type Pace struct {
	ctx     context.Context
	started time.Time
	bytes   int64
}

// NewPace starts the pace of one run. It is used by one goroutine.
func NewPace(ctx context.Context) *Pace { return &Pace{ctx: ctx, started: time.Now()} }

// Reader reads r at the pace of the run.
func (p *Pace) Reader(r io.Reader) io.Reader { return paced{p, r} }

type paced struct {
	p *Pace
	r io.Reader
}

func (r paced) Read(b []byte) (int, error) {
	p := r.p
	if len(b) > readChunk {
		b = b[:readChunk]
	}
	early := time.Duration(float64(p.bytes)/readRate*float64(time.Second)) - time.Since(p.started)
	if early < 0 {
		// Behind the schedule: the start moves forward, so that the lost time is not made up by reading faster.
		p.started, early = p.started.Add(-early), 0
	}
	select {
	case <-p.ctx.Done():
		return 0, p.ctx.Err()
	case <-time.After(early):
	}
	n, err := r.r.Read(b)
	p.bytes += int64(n)
	return n, err
}
