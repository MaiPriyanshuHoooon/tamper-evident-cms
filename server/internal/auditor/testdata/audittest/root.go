package audittest

// Root is the DER of the root certificate, for a test that hands it to a built program as a file.
func (p *PKI) Root() []byte { return p.root.Raw }
