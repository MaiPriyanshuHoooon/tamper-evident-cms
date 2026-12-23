package auditlog

import (
	"context"
	"strings"
)

// Request is what is known of the audit event of one request: each request gives exactly one (SDS §12). It is
// used by the goroutine of the request only.
type Request struct {
	Done   bool   // the event is stored
	Detail string // what the request does, besides its address: the ledger action
	Target string // what it is about: the case numbers
}

type requestKey struct{}

// ForRequest returns a context that carries the event of one request.
func ForRequest(ctx context.Context) (context.Context, *Request) {
	r := &Request{}
	return context.WithValue(ctx, requestKey{}, r), r
}

// Written tells that the event of the request in ctx is stored. It does nothing where ctx carries no request.
func Written(ctx context.Context) {
	if r, ok := ctx.Value(requestKey{}).(*Request); ok {
		r.Done = true
	}
}

// About records what the request in ctx does and which cases it is about, for its event. Only checked values may
// be given: never text as the caller wrote it.
func About(ctx context.Context, detail string, cases ...string) {
	if r, ok := ctx.Value(requestKey{}).(*Request); ok {
		r.Detail, r.Target = detail, strings.Join(cases, " ")
	}
}
