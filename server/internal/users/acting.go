package users

// An acting officer for fixed dates (FR-AUTH-06, ADR-035). The Super Admin proposes an appointment, or the early
// end of one, with acting.proposed; user.confirmed confirms it, by the Lab Manager for a Team Lead's post and by
// the Auditor for a Lab Manager's (FR-ADM-04). An appointment changes no user. Whether it is in force is judged
// from the blocks and a time, so nothing has to run when it ends.

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

const actionActing = "acting.proposed"

// india is the zone of the days of an appointment. IST has no summer time.
var india = time.FixedZone("IST", 5*3600+30*60)

// mayBegin reports whether an appointment proposed at signed may name from: a later time, or the start of the day of
// the proposal in India, for an absence that starts that day. Its rights begin only with the confirmation.
func mayBegin(from, signed time.Time) bool {
	y, m, d := signed.In(india).Date()
	return signed.Before(from) || from.Equal(time.Date(y, m, d, 0, 0, 0, 0, india))
}

// Appointment says that UserID acts for For in Role from From up to, not at, Until, and not before Confirmed.
type Appointment struct {
	Proposal  string // the one-time ID of the block that proposed it
	UserID    string
	For       string
	Role      auth.Role // the role acted in: that of For
	From      time.Time
	Until     time.Time
	LastBlock int64     // number of the confirming block
	Confirmed time.Time // the time the confirming block was saved: no rights before it
	EndBlock  int64     // number of the block that confirmed its early end; 0 while it was not ended
}

// Data is what an appointment's blocks hold, as the text they hold it in.
func (a Appointment) Data() map[string]any {
	return map[string]any{"user_id": a.UserID, "for": a.For, "role": string(a.Role),
		"from": a.From.UTC().Format(time.RFC3339), "until": a.Until.UTC().Format(time.RFC3339)}
}

// overlaps reports whether the two hold at one time and share a person: nobody acts twice, is acted for twice, or
// is acted for while acting.
func (a Appointment) overlaps(b Appointment) bool {
	return a.From.Before(b.Until) && b.From.Before(a.Until) &&
		(a.UserID == b.UserID || a.UserID == b.For || a.For == b.UserID || a.For == b.For)
}

// standIn is the own role of an officer who may act in the role.
var standIn = map[auth.Role]auth.Role{auth.LabManager: auth.TeamLead, auth.TeamLead: auth.Analyst}

// personsHold reports whether both persons are active and hold the roles that an appointment needs, as recordOf
// gives them.
func personsHold(a Appointment, recordOf func(string) (User, bool)) bool {
	who, known := recordOf(a.UserID)
	absent, knownToo := recordOf(a.For)
	return known && knownToo && who.Active && absent.Active && absent.Role == a.Role && who.Role == standIn[a.Role]
}

// confirms reports whether role confirms an appointment for the role actedIn: as for a change of that account.
func confirms(role, actedIn auth.Role) bool {
	return confirmerMayChange(role, User{Role: actedIn}, User{Role: actedIn})
}

// ChangeSigners is who proposes and who confirms a change of the record of a user with the role of.
func ChangeSigners(of auth.Role) (proposer, confirmer auth.Role) {
	for _, role := range auth.Roles() {
		if proposerMayChange(role, User{Role: of}, true, User{Role: of}) {
			proposer = role
		}
		if confirms(role, of) {
			confirmer = role
		}
	}
	return proposer, confirmer
}

type appointment struct {
	Appointment
	signed []userBlock // the proposal and the confirmation, for the check of their signatures
}

// actingProposal waits for user.confirmed. ends is the appointment it ends, or nil for a new one.
type actingProposal struct {
	n         int64
	id        string
	proposer  string
	rec       Appointment
	ends      *appointment
	block     *userBlock // nil for a draft, and in a court package
	confirmed int64      // number of the confirming block; 0 while it waits
}

// data is what the proposal holds, and what its confirmation may show.
func (p *actingProposal) data() map[string]any {
	d := p.rec.Data()
	if p.ends != nil {
		d["ends"] = p.ends.Proposal
	}
	return d
}

// appointments are those of a projection: the confirmed ones and the proposals.
type appointments struct {
	list      []*appointment
	proposals []*actingProposal
}

func (s *appointments) proposal(id string) *actingProposal {
	for _, p := range s.proposals {
		if p.id == id {
			return p
		}
	}
	return nil
}

func (s *appointments) confirmed(id string) *appointment {
	for _, a := range s.list {
		if a.Proposal == id {
			return a
		}
	}
	return nil
}

// free reports whether no appointment that was not ended overlaps a.
func (s *appointments) free(a Appointment) bool {
	return !slices.ContainsFunc(s.list, func(o *appointment) bool { return o.EndBlock == 0 && o.overlaps(a) })
}

// acting is the appointment of userID in force at time at, as the blocks before block n give it.
func (s *appointments) acting(n int64, userID string, at time.Time, recordOf func(string) (User, bool)) (*appointment, bool) {
	for _, a := range s.list {
		if a.UserID == userID && a.LastBlock < n && (a.EndBlock == 0 || a.EndBlock >= n) &&
			!at.Before(a.From) && !at.Before(a.Confirmed) && at.Before(a.Until) && personsHold(a.Appointment, recordOf) {
			return a, true
		}
	}
	return nil, false
}

// readProposal reads the data of acting.proposed: {"ends": id}, or exactly the fields of an appointment.
func (s *appointments) readProposal(n int64, data json.RawMessage) (Appointment, *appointment, error) {
	var none Appointment
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return none, nil, refuse(n, "data must be an object")
	}
	if _, ok := probe["ends"]; ok {
		m, err := dataFields(n, data, "ends")
		if err != nil {
			return none, nil, err
		}
		id, err := text(n, m["ends"], "ends")
		if err != nil {
			return none, nil, err
		}
		a := s.confirmed(id)
		if a == nil || a.EndBlock != 0 {
			return none, nil, refuse(n, "no appointment in force to end")
		}
		return a.Appointment, a, nil
	}
	m, err := dataFields(n, data, "user_id", "for", "role", "from", "until")
	if err != nil {
		return none, nil, err
	}
	v := map[string]string{}
	for name, raw := range m {
		if v[name], err = text(n, raw, name); err != nil {
			return none, nil, err
		}
	}
	a := Appointment{UserID: v["user_id"], For: v["for"], Role: auth.Role(v["role"])}
	for name, into := range map[string]*time.Time{"from": &a.From, "until": &a.Until} {
		t, err := time.Parse(time.RFC3339, v[name])
		if err != nil || !strings.HasSuffix(v[name], "Z") || t.Format(time.RFC3339) != v[name] {
			return none, nil, refuse(n, "%s must be UTC whole seconds with Z", name)
		}
		*into = t
	}
	return a, nil, nil
}

// propose judges acting.proposed, signed at the time signed. The actor has passed actorCert.
func (s *appointments) propose(n int64, id, actor string, role auth.Role, signed time.Time, data json.RawMessage,
	byID map[string]User, block *userBlock) error {
	if role != auth.SuperAdmin {
		return refuse(n, "only the Super Admin proposes an appointment")
	}
	a, ends, err := s.readProposal(n, data)
	if err != nil {
		return err
	}
	if ends != nil {
		if !signed.Before(a.Until) {
			return refuse(n, "the appointment is over")
		}
	} else {
		a.Proposal = id
		switch {
		case !mayBegin(a.From, signed):
			return refuse(n, "an appointment begins on the day of its proposal at the earliest")
		case !a.From.Before(a.Until):
			return refuse(n, "an appointment ends after it begins")
		case !personsHold(a, lookIn(byID)):
			return refuse(n, "a Team Lead acts for an active Lab Manager and an Analyst for an active Team Lead")
		case !s.free(a):
			return refuse(n, "one of the two has another appointment in these dates")
		}
	}
	s.proposals = append(s.proposals, &actingProposal{n: n, id: id, proposer: actor, rec: a, ends: ends, block: block})
	return nil
}

// confirm judges user.confirmed of the proposal p. The actor has passed actorCert.
func (s *appointments) confirm(n int64, p *actingProposal, actor string, role auth.Role, signed, saved time.Time,
	data json.RawMessage, byID map[string]User, block *userBlock) error {
	if err := p.shows(n, data); err != nil {
		return err
	}
	proposer := byID[p.proposer]
	switch {
	case p.confirmed != 0:
		return refuse(n, "proposal already confirmed")
	case actor == p.proposer:
		return refuse(n, "the proposer may not confirm")
	case !proposer.Active || proposer.Role != auth.SuperAdmin:
		return refuse(n, "proposer %s is no longer an active Super Admin", p.proposer)
	case !confirms(role, p.rec.Role):
		return refuse(n, "%s may not confirm this appointment", role)
	case !signed.Before(p.rec.Until):
		return refuse(n, "the appointment is over")
	}
	switch {
	case p.ends != nil && p.ends.EndBlock != 0:
		return refuse(n, "the appointment has ended already")
	case p.ends == nil && !personsHold(p.rec, lookIn(byID)):
		return refuse(n, "the two no longer have these roles and active accounts")
	case p.ends == nil && !s.free(p.rec):
		return refuse(n, "one of the two has another appointment in these dates")
	}
	s.take(n, saved, p, block)
	return nil
}

// shows refuses a confirmation that shows anything else than the proposal holds; it may name the proposal alone.
func (p *actingProposal) shows(n int64, data json.RawMessage) error {
	var shown map[string]any
	if err := json.Unmarshal(data, &shown); err != nil {
		return refuse(n, "data must be an object")
	}
	if len(shown) == 1 {
		return nil
	}
	want := p.data()
	want["proposal"] = p.id
	if !maps.Equal(shown, want) {
		return refuse(n, "what is shown differs from the proposal")
	}
	return nil
}

// take puts the proposal p in force with the confirming block n, saved at saved.
func (s *appointments) take(n int64, saved time.Time, p *actingProposal, block *userBlock) {
	p.confirmed = n
	if p.ends != nil {
		p.ends.EndBlock = n
		return
	}
	a := &appointment{Appointment: p.rec}
	a.LastBlock, a.Confirmed = n, saved
	if p.block != nil && block != nil {
		a.signed = []userBlock{*p.block, *block}
	}
	s.list = append(s.list, a)
}

func lookIn(byID map[string]User) func(string) (User, bool) {
	return func(id string) (User, bool) { u, ok := byID[id]; return u, ok }
}

// waiting are the proposals that can still be confirmed, apart from their times.
func (s *appointments) waiting(byID map[string]User) []*actingProposal {
	var out []*actingProposal
	for _, p := range s.proposals {
		switch {
		case p.confirmed != 0:
		case p.ends != nil:
			if p.ends.EndBlock == 0 {
				out = append(out, p)
			}
		case personsHold(p.rec, lookIn(byID)) && s.free(p.rec):
			out = append(out, p)
		}
	}
	return out
}

// Acting returns the appointment of userID in force at time at, as the blocks numbered below n give it: confirmed,
// not ended, at within its times, and both persons still active in their roles.
func (h History) Acting(n int64, userID string, at time.Time) (Appointment, bool) {
	a, ok := h.acting.acting(n, userID, at, func(id string) (User, bool) { return h.At(n, id) })
	if !ok {
		return Appointment{}, false
	}
	return a.Appointment, true
}

// Appointments returns the confirmed appointments that were not ended early and are not over at now, the first to
// begin first.
func (h History) Appointments(now time.Time) []Appointment {
	out := []Appointment{}
	for _, a := range h.acting.list {
		if a.EndBlock == 0 && now.Before(a.Until) {
			out = append(out, a.Appointment)
		}
	}
	slices.SortStableFunc(out, func(a, b Appointment) int { return a.From.Compare(b.From) })
	return out
}

// CheckAppointment checks the signatures of the two blocks that made the appointment and of every user block
// before them, as VerifiedHistory checks them. A server that reads stored blocks as checked uses it before it gives
// anyone rights: rows put into the database then give none, also not rows that first make the users who sign the
// appointment.
//
// limit: each call checks every user block again. The upgrade path is to remember, by block code, what was checked.
func (h History) CheckAppointment(ctx context.Context, proposal string, roots *x509.CertPool, lists *auth.RevocationLists) error {
	a := h.acting.confirmed(proposal)
	if a == nil || len(a.signed) != 2 {
		return fmt.Errorf("%w: no signed appointment %s", ErrRefused, proposal)
	}
	// The signatures were accepted when the blocks were stored, so a list that is out of date by now does not count.
	for _, b := range h.checked {
		if b.n > a.LastBlock {
			break
		}
		for i, sig := range b.env.Signatures {
			if err := auth.CheckStoredSignature(ctx, lists, sig, b.env.Content, roots, b.registered[i], b.env.SavedAt); err != nil {
				return fmt.Errorf("users: block %d: %w", b.n, err)
			}
		}
	}
	return nil
}
