package main

// F10.1 (FR-AUTH-06, FR-VER-01): cms-verify accepts an acting step only with the appointment in the package.

import (
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestVerify_AnActingStepNeedsTheAppointment_FR_AUTH_06_FR_VER_01(t *testing.T) {
	s := courttest.New(t, func(c *audittest.Chain) {
		c.AddUser(audittest.TL2)
		c.Appoint(audittest.AU, audittest.TL2, audittest.LM, c.At.Add(time.Second), c.At.Add(48*time.Hour))
		c.At = c.At.Add(time.Second)
		c.Push(c.Acting(audittest.TL2, audittest.LM, courttest.CaseA, "item.kept", map[string]any{"items": []any{"M-2"},
			"reasons": []any{map[string]any{"mark": "M-2", "reason": "Appeal pending"}}}))
	})
	x := fixtureOf(t, s)
	code, out := x.check(x.f.Folder(t))
	passed(t, code, out, "a package with an acting step")

	var appointment string
	for _, name := range x.f.Names("users/") {
		e, err := ledger.ParseEnvelope(x.f[name])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(string(e.Content), `"action":"acting.proposed"`) {
			appointment = name
		}
	}
	if appointment == "" {
		t.Fatalf("the package does not hold the appointment: %v", x.f.Names("users/"))
	}
	f := x.f.Clone()
	delete(f, appointment)
	code, out = x.check(f.Folder(t))
	failed(t, code, out, "the appointment taken away")
}
