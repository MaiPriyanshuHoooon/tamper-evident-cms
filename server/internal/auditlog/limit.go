package auditlog

// Anyone on the network can send requests that nobody has signed in for, and nothing is ever removed from the
// audit log, so the entries of such requests are limited (FR-LOG-01, D-59, SDS §2.8). The requests are answered
// as before. The main server uses this for requests without a session, the Auditor server for calls on the
// officers' address without a good certificate.

import (
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"
)

const (
	limitPerAddress = 60 // entries a minute for one address
	limitInAll      = 600
	limitMinute     = time.Minute

	actionLimit   = "audit.limit"    // a limit was reached
	actionLeftOut = "audit.left_out" // how many more requests had no entry
)

// Limit counts the entries of one minute. It holds at most limitInAll addresses.
//
// limit: held in the memory of one server process. A server that stops loses the count of the minute that runs,
// and a second process would count on its own.
type Limit struct {
	now   func() time.Time
	queue func(Event) error

	mu      sync.Mutex
	end     time.Time      // of the minute that is counted; zero when none is
	entries map[string]int // written in this minute, by address
	total   int
	left    map[string]int // left out, by the address that reached its limit; "" for the limit in all
}

// NewLimit returns a Limit by the clock now. queue stores the entries of the limit itself.
func NewLimit(now func() time.Time, queue func(Event) error) *Limit {
	return &Limit{now: now, queue: queue}
}

type limitNote struct{ action, ip, target string }

// Admit tells whether the request from ip gets its entry. The first one over a limit gives an entry that says so.
func (l *Limit) Admit(ip string) bool {
	l.mu.Lock()
	now := l.now()
	notes := l.turn(now)
	if l.end.IsZero() {
		l.end, l.entries, l.left = now.Add(limitMinute), map[string]int{}, map[string]int{}
	}
	ok, over := false, ip
	switch {
	case l.entries[ip] >= limitPerAddress:
	case l.total >= limitInAll:
		over = ""
	default:
		ok = true
		l.entries[ip]++
		l.total++
	}
	if !ok {
		if len(l.left) == 0 { // told when the minute ends, also when no request follows
			end := l.end
			time.AfterFunc(end.Sub(now), func() {
				l.mu.Lock()
				var notes []limitNote
				if l.end.Equal(end) {
					notes = l.close()
				}
				l.mu.Unlock()
				l.write(notes)
			})
		}
		if l.left[over] == 0 {
			notes = append(notes, limitNote{actionLimit, over, ""})
		}
		l.left[over]++
	}
	l.mu.Unlock()
	l.write(notes)
	return ok
}

// Flush writes what was left out of a minute that is over.
func (l *Limit) Flush() {
	l.mu.Lock()
	notes := l.turn(l.now())
	l.mu.Unlock()
	l.write(notes)
}

// turn closes the minute if it is over. It is called with l.mu held.
func (l *Limit) turn(now time.Time) []limitNote {
	if l.end.IsZero() || now.Before(l.end) {
		return nil
	}
	return l.close()
}

// close ends the minute. It is called with l.mu held.
func (l *Limit) close() (notes []limitNote) {
	for _, ip := range slices.Sorted(maps.Keys(l.left)) {
		// The first request left out has its entry: the one that says the limit was reached.
		switch more := l.left[ip] - 1; {
		case more == 1:
			notes = append(notes, limitNote{actionLeftOut, ip, "1 more request"})
		case more > 1:
			notes = append(notes, limitNote{actionLeftOut, ip, strconv.Itoa(more) + " more requests"})
		}
	}
	l.end, l.entries, l.left, l.total = time.Time{}, nil, nil, 0
	return notes
}

// write queues the entries of the limit. They are of no one request.
func (l *Limit) write(notes []limitNote) {
	for _, n := range notes {
		err := l.queue(Event{Time: l.now(), IP: n.ip, Action: n.action, Target: n.target, Result: "alert"})
		if err != nil {
			slog.Error("auditlog: a limit of the audit log was not recorded", "action", n.action, "address", n.ip,
				"requests", n.target, "err", err)
		}
	}
}
