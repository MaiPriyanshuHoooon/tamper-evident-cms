package api

// Anyone on the network can send requests without a session, and nothing is ever removed from the audit log, so
// the entries of such requests are limited (FR-LOG-01, D-59, SDS §2.8). The requests are answered as before. A
// signed-in officer's requests are not limited, and a failed sign-in is recorded by the sign-in itself, which
// has limits of its own.

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
)

const (
	anonPerAddress = 60 // entries a minute for one address
	anonInAll      = 600
	anonMinute     = time.Minute

	actionLimit   = "audit.limit"    // a limit was reached
	actionLeftOut = "audit.left_out" // how many more requests had no entry
)

// anonLimit counts the entries of one minute. It holds at most anonInAll addresses.
//
// limit: held in the memory of one server process. A server that stops loses the count of the minute that runs,
// and a second process would count on its own.
type anonLimit struct {
	now func() time.Time
	db  auditlog.Execer

	mu      sync.Mutex
	end     time.Time      // of the minute that is counted; zero when none is
	entries map[string]int // written in this minute, by address
	total   int
	left    map[string]int // left out, by the address that reached its limit; "" for the limit in all
}

type limitNote struct{ action, ip, target string }

// admit tells whether the request without a session from ip gets its entry. The first one over a limit gives an
// entry that says so.
func (l *anonLimit) admit(ip string) bool {
	l.mu.Lock()
	now := l.now()
	notes := l.turn(now)
	if l.end.IsZero() {
		l.end, l.entries, l.left = now.Add(anonMinute), map[string]int{}, map[string]int{}
	}
	ok, over := false, ip
	switch {
	case l.entries[ip] >= anonPerAddress:
	case l.total >= anonInAll:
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

// flush writes what was left out of a minute that is over.
func (l *anonLimit) flush() {
	l.mu.Lock()
	notes := l.turn(l.now())
	l.mu.Unlock()
	l.write(notes)
}

// turn closes the minute if it is over. It is called with l.mu held.
func (l *anonLimit) turn(now time.Time) []limitNote {
	if l.end.IsZero() || now.Before(l.end) {
		return nil
	}
	return l.close()
}

// close ends the minute. It is called with l.mu held.
func (l *anonLimit) close() (notes []limitNote) {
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

// write queues the entries. They are of no one request, so no request's context is used.
func (l *anonLimit) write(notes []limitNote) {
	for _, n := range notes {
		ctx, cancel := context.WithTimeout(context.Background(), auditWait)
		err := auditlog.Queue(ctx, l.db, auditlog.Event{Time: time.Now(), IP: n.ip, Action: n.action, Target: n.target,
			Result: "alert"})
		cancel()
		if err != nil {
			slog.Error("api: a limit of the audit log was not recorded", "action", n.action, "address", n.ip,
				"requests", n.target, "err", err)
		}
	}
}
