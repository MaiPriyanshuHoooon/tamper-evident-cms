package main

// F10.1 (FR-AUTH-06, FR-CRT-01, FR-VER-01): a package of a case in which one officer acted under two appointments,
// the first ended early. The second may have been given for dates that overlap those first planned for the first,
// so the package needs the early end to tell them apart.

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestVerify_AnAppointmentAfterOneEndedEarly_FR_AUTH_06_FR_CRT_01_FR_VER_01(t *testing.T) {
	s := courttest.New(t, func(c *audittest.Chain) {
		c.AddUser(audittest.TL2)
		reseal := func(forActor audittest.Actor, mark string) {
			c.Push(c.Acting(audittest.AN2, forActor, courttest.CaseA, "item.reseal_assigned", map[string]any{
				"items": []any{mark}, "analyst": audittest.AN.ID,
				"reasons": []any{map[string]any{"mark": mark, "reason": "On leave"}}}))
		}
		appoint := func(forActor audittest.Actor, until time.Time) string {
			id := c.Appoint(audittest.LM, audittest.AN2, forActor, c.At.Add(time.Second), until)
			c.At = c.At.Add(time.Second)
			return id
		}
		until := c.At.Add(48 * time.Hour)
		first := appoint(audittest.TL, until)
		reseal(audittest.TL, "M-1")
		end := c.DSC(audittest.SA, "", "acting.proposed", map[string]any{"ends": first})
		c.Push(end)
		var content struct{ ID string }
		if err := json.Unmarshal(end.Content, &content); err != nil {
			t.Fatal(err)
		}
		c.Confirm(audittest.LM, content.ID)
		appoint(audittest.TL2, until.Add(-time.Hour))
		reseal(audittest.TL2, "M-2")
	})
	x := fixtureOf(t, s)
	code, out := x.check(x.f.Folder(t))
	passed(t, code, out, "a package with a second appointment after one ended early")
}
