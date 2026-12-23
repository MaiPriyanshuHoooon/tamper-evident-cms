package api_test

// Requests without a session write to a log that nothing is removed from, so their entries are limited (FR-LOG-01,
// D-59): at most 60 a minute for one address and 600 a minute in all.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// stranger sends one request without a session, from address, to an address that the server does not have.
func (w *world) stranger(address string) {
	w.t.Helper()
	r := request(nil, "GET", "/api/nothing", "", nil)
	r.RemoteAddr = address + ":40000"
	if rec := w.serveReq(r); rec.Code != http.StatusNotFound {
		w.t.Fatalf("a request from %s: status %d, want 404 as before", address, rec.Code)
	}
}

// entriesSince counts the entries after the first skip ones as "action ip target".
func (w *world) entriesSince(skip int) map[string]int {
	out := map[string]int{}
	for _, e := range w.audit()[skip:] {
		out[strings.TrimRight(e["action"]+" | "+e["ip"]+" | "+e["target"], " |")]++
	}
	return out
}

func wantEntries(t *testing.T, got, want map[string]int) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("entries:\n%v\nwant\n%v", got, want)
	}
}

func TestAuditLog_RequestsWithoutASessionAreLimitedByAddress_FR_LOG_01(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	before := len(w.audit())
	const one, other = "10.9.0.1", "10.9.0.2"
	for range 70 {
		w.stranger(one)
	}
	w.stranger(other)
	wantEntries(t, w.entriesSince(before), map[string]int{
		"GET /api/nothing | " + one:   60,
		"audit.limit | " + one:        1,
		"GET /api/nothing | " + other: 1,
	})

	// An officer's requests are all recorded, and so is a failed sign-in, from the same address.
	before = len(w.audit())
	l := w.as(uIO)
	for _, r := range []*http.Request{
		request(l, "GET", "/api/nothing", "", nil),
		request(nil, "POST", "/api/sign-in", "application/json", strings.NewReader(`{"user_id":"nobody"}`)),
	} {
		r.RemoteAddr = one + ":40000"
		w.serveReq(r)
	}
	wantEntries(t, w.entriesSince(before), map[string]int{"GET /api/nothing | " + one: 1, "signin | " + one: 1})

	// The next minute: what was left out is told once, and the address is recorded again.
	before = len(w.audit())
	w.advance(time.Minute)
	w.stranger(one)
	w.stranger(one)
	wantEntries(t, w.entriesSince(before), map[string]int{
		"audit.left_out | " + one + " | 9 more requests": 1,
		"GET /api/nothing | " + one:                      2,
	})
}

func TestAuditLog_RequestsWithoutASessionAreLimitedInAll_FR_LOG_01(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	before := len(w.audit())
	for i := range 605 {
		w.stranger(fmt.Sprintf("10.8.0.%d", i/50))
	}
	got := w.entriesSince(before)
	recorded := 0
	for i := range 13 {
		recorded += got[fmt.Sprintf("GET /api/nothing | 10.8.0.%d", i)]
	}
	if recorded != 600 || got["audit.limit"] != 1 || len(w.audit())-before != 601 {
		t.Fatalf("%d requests and %d notices recorded, want 600 and 1: %v", recorded, got["audit.limit"], got)
	}
	before = len(w.audit())
	w.advance(time.Minute)
	l := w.as(uIO) // any request after the minute ends it, an officer's too
	w.serveReq(request(l, "GET", "/api/nothing", "", nil))
	wantEntries(t, w.entriesSince(before), map[string]int{
		"audit.left_out |  | 4 more requests": 1,
		"GET /api/nothing | " + addrA:         1,
	})
}

// The count is told when the minute ends, also when no request follows.
func TestAuditLog_WhatWasLeftOutIsToldWhenTheMinuteEnds_FR_LOG_01(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	const one = "10.9.0.3"
	for range 60 {
		w.stranger(one)
	}
	w.advance(time.Minute - 200*time.Millisecond)
	w.stranger(one)
	w.stranger(one)
	before := len(w.audit())
	for end := time.Now().Add(10 * time.Second); len(w.audit()) == before && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	wantEntries(t, w.entriesSince(before), map[string]int{"audit.left_out | " + one + " | 1 more request": 1})
}
