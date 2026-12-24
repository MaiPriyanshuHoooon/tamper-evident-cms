package signer

import (
	"io"
	"time"
)

// The disk is an outside boundary: a test puts a slow or counting reader in front of the picked files.
func SlowDisk(p *Program, wrap func(io.Reader) io.Reader) { p.disk = wrap }

// ClickWait sets how long a click waits for a reading before the window shows its progress.
func ClickWait(p *Program, d time.Duration) { p.clickWait = d }

// Received counts the receipts the program remembers.
func Received(p *Program) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.received)
}
