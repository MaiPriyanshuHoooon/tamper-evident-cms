package signer

// Received counts the receipts the program remembers.
func Received(p *Program) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.received)
}
