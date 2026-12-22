package api

// The open sign-in challenges and the counts of wrong attempts (SDS §12).
//
// limit: both are held in the memory of one server process. A restart loses
// them: an officer with an open challenge only tries again, and the counts start
// from nothing. A second server process would need them in the database.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sync"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const (
	challengeLife    = 10 * time.Minute
	challengesPerIP  = 50
	challengesAtOnce = 10_000

	attemptWindow   = 15 * time.Minute
	accountFailures = 5
	addressFailures = 20
	// countedAtOnce bounds the counts kept for attempts without a token.
	countedAtOnce = 10_000
)

type openChallenge struct {
	raw     []byte
	address string
	expires time.Time
}

type challenges struct {
	mu         sync.Mutex
	open       map[string]openChallenge // by ID
	perAddress map[string]int
}

func newChallenges() *challenges {
	return &challenges{open: map[string]openChallenge{}, perAddress: map[string]int{}}
}

func random32() []byte {
	b := make([]byte, 32)
	rand.Read(b) // never returns an error; it ends the program if it cannot read
	return b
}

// issue makes a challenge in the form the signing program signs. It refuses
// when the address or the whole store is full; a challenge already given is
// never pushed out.
func (c *challenges) issue(address string, now time.Time) (id string, raw []byte, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	full := func() bool { return c.perAddress[address] >= challengesPerIP || len(c.open) >= challengesAtOnce }
	if full() {
		for id, o := range c.open {
			if now.After(o.expires) {
				c.remove(id, o)
			}
		}
		if full() {
			return "", nil, false
		}
	}
	id = hex.EncodeToString(random32())
	raw = []byte("cms-sign-in:v1:" + hex.EncodeToString(random32()))
	c.open[id] = openChallenge{raw: raw, address: address, expires: now.Add(challengeLife)}
	c.perAddress[address]++
	return id, raw, true
}

// remove is called with c.mu held.
func (c *challenges) remove(id string, o openChallenge) {
	delete(c.open, id)
	if c.perAddress[o.address]--; c.perAddress[o.address] == 0 {
		delete(c.perAddress, o.address)
	}
}

// take uses up a challenge and returns it, or nil if it is unknown, used or expired.
func (c *challenges) take(id string, now time.Time) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	o, ok := c.open[id]
	if !ok {
		return nil
	}
	c.remove(id, o)
	if now.After(o.expires) {
		return nil
	}
	return o.raw
}

// countKey names one count. The value is kept as a hash, so that a long typed
// ID costs no more memory than a short one.
type countKey struct {
	kind  byte
	value [32]byte
}

const (
	byToken   = 't' // attempts that show the account's token
	byUserID  = 'u' // attempts without it, on one typed ID
	byAddress = 'a' // attempts without it, from one address
)

func key(kind byte, value string) countKey { return countKey{kind, sha256.Sum256([]byte(value))} }

type limit struct {
	key countKey
	max int
}

// limitsFor picks the counts an attempt belongs to. The token holder has a
// count of their own, so that nobody without the token can keep them out.
func limitsFor(c auth.Caller, userID, address string) []limit {
	if c.HasToken {
		return []limit{{key(byToken, userID), accountFailures}}
	}
	return []limit{{key(byUserID, userID), accountFailures}, {key(byAddress, address), addressFailures}}
}

type limiter struct {
	mu       sync.Mutex
	failures map[countKey][]time.Time // the attempts of the last attemptWindow
}

func newLimiter() *limiter { return &limiter{failures: map[countKey][]time.Time{}} }

func expired(now time.Time) func(time.Time) bool {
	return func(t time.Time) bool { return now.Sub(t) >= attemptWindow }
}

// admit counts one attempt against every limit, as a failure until clear says
// otherwise. If a limit is reached it counts nothing and returns how long to wait.
func (l *limiter) admit(now time.Time, limits ...limit) (wait time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, lim := range limits {
		times, seen := l.failures[lim.key]
		times = slices.DeleteFunc(times, expired(now))
		if seen {
			l.failures[lim.key] = times
		} else if lim.key.kind != byToken && !l.room(now) {
			// The counts of token holders are one per account, so they are not
			// bounded here, and a flood of made-up IDs cannot lock an officer out.
			return attemptWindow
		}
		if len(times) >= lim.max {
			wait = max(wait, times[0].Add(attemptWindow).Sub(now))
		}
	}
	if wait == 0 {
		for _, lim := range limits {
			l.failures[lim.key] = append(l.failures[lim.key], now)
		}
	}
	return wait
}

// room reports whether another count may be started, dropping those that have
// run out. It is called with l.mu held.
func (l *limiter) room(now time.Time) bool {
	if len(l.failures) < countedAtOnce {
		return true
	}
	for k, times := range l.failures {
		if !slices.ContainsFunc(times, func(t time.Time) bool { return !expired(now)(t) }) {
			delete(l.failures, k)
		}
	}
	return len(l.failures) < countedAtOnce
}

// clear forgets the counts of an account after a success. The count of the
// address stays: one known account must not give endless guesses at others.
func (l *limiter) clear(userID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key(byToken, userID))
	delete(l.failures, key(byUserID, userID))
}
