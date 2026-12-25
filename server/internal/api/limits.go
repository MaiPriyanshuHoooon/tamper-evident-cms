package api

// What is held for a short time (open challenges, prepared installation steps) and the
// counts of wrong attempts (SDS §12).
//
// limit: all are held in the memory of one server process. A restart loses
// them: an officer only tries again, and the counts start from nothing. A second server process would need them in the database.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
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

// counted is the address as the counts take it. One computer has all the IPv6 addresses of its /64 to choose from,
// so they count as one.
func counted(address string) string {
	ip, err := netip.ParseAddr(address)
	if err != nil || !ip.Is6() || ip.Is4In6() {
		return address
	}
	network, _ := ip.Prefix(64) // cannot fail: 64 is within an IPv6 address
	return network.String()
}

// held keeps values under IDs for a limited time, in memory, with a bound for one address and in all. What is
// held is pushed out to make room only where displace is set.
type held[T any] struct {
	mu          sync.Mutex
	open        map[string]heldValue[T] // by ID
	perAddress  map[string]int
	life        time.Duration
	mostAddress int
	mostInAll   int
	// displace: when the whole store is full, the oldest value of the address that holds the most makes room
	// for an address that holds fewer, so that no set of addresses can keep all others out.
	displace bool
}

type heldValue[T any] struct {
	value   T
	address string
	expires time.Time
}

func newHeld[T any](life time.Duration, perAddress, atOnce int) *held[T] {
	return &held[T]{open: map[string]heldValue[T]{}, perAddress: map[string]int{},
		life: life, mostAddress: perAddress, mostInAll: atOnce}
}

func random32() []byte {
	b := make([]byte, 32)
	rand.Read(b) // never returns an error; it ends the program if it cannot read
	return b
}

// put holds value under id. It refuses when the address or the whole store is full.
func (h *held[T]) put(id string, value T, address string, now time.Time) bool {
	address = counted(address)
	h.mu.Lock()
	defer h.mu.Unlock()
	full := func() bool { return h.perAddress[address] >= h.mostAddress || len(h.open) >= h.mostInAll }
	if full() {
		for id, o := range h.open {
			if now.After(o.expires) {
				h.remove(id, o)
			}
		}
		if full() && (!h.displace || h.perAddress[address] >= h.mostAddress || !h.dropFromBusiest(h.perAddress[address])) {
			return false
		}
	}
	h.open[id] = heldValue[T]{value: value, address: address, expires: now.Add(h.life)}
	h.perAddress[address]++
	return true
}

// dropFromBusiest removes the oldest value of the address that holds the most, if that is more than one and more
// than held. It is called with h.mu held.
//
// limit: the whole store is read, once for each value added to a full store. Addresses that hold one value each
// still fill it: that takes as many addresses as the store has places.
func (h *held[T]) dropFromBusiest(held int) bool {
	busiest, most := "", max(held, 1)
	for address, n := range h.perAddress {
		if n > most {
			busiest, most = address, n
		}
	}
	if busiest == "" {
		return false
	}
	var oldest string
	var found heldValue[T]
	for id, o := range h.open {
		// All values of one store live equally long, so the one that expires first is the oldest.
		if o.address == busiest && (oldest == "" || o.expires.Before(found.expires)) {
			oldest, found = id, o
		}
	}
	h.remove(oldest, found)
	return true
}

// remove is called with h.mu held.
func (h *held[T]) remove(id string, o heldValue[T]) {
	delete(h.open, id)
	if h.perAddress[o.address]--; h.perAddress[o.address] == 0 {
		delete(h.perAddress, o.address)
	}
}

// take uses up what is held under id. It is false if that is unknown, used or expired.
func (h *held[T]) take(id string, now time.Time) (value T, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	o, ok := h.open[id]
	if !ok {
		return value, false
	}
	h.remove(id, o)
	if now.After(o.expires) {
		return value, false
	}
	return o.value, true
}

// The purposes of a challenge, as its text names them.
const (
	forSignIn = "sign-in"
	forSetUp  = "set-up"
)

type challenges struct {
	*held[[]byte]
	purpose string
}

func newChallenges(purpose string) *challenges {
	store := newHeld[[]byte](challengeLife, challengesPerIP, challengesAtOnce)
	store.displace = true
	return &challenges{store, purpose}
}

// issue makes a challenge in the form the signing program signs. It names its
// purpose and server, the address of the pages that may ask for its signature,
// so that a signature made for one server is no use at another (M6 A6). It
// refuses when the address is full, or the whole store and no address holds more than this one would.
func (c *challenges) issue(address, server string, now time.Time) (id string, raw []byte, ok bool) {
	id = hex.EncodeToString(random32())
	raw = []byte("cms-sign-in:v2:" + c.purpose + ":" + server + ":" + hex.EncodeToString(random32()))
	if !c.put(id, raw, address, now) {
		return "", nil, false
	}
	return id, raw, true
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

func key(kind byte, value string) countKey {
	if kind == byAddress {
		value = counted(value)
	}
	return countKey{kind, sha256.Sum256([]byte(value))}
}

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
