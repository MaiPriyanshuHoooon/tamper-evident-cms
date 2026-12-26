package main

// The made-up officers and cases. Every one is made through the server's own addresses, as the pages make them,
// and every record is signed with the officer's key. Nothing is written into the ledger directly.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/textproto"
	"strings"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
)

type officer struct {
	id, name, password, pin string
	role                    auth.Role
	key                     *ecdsa.PrivateKey
	cert                    *x509.Certificate
	totp, auditorTOTP       []byte // of the authenticator, on each server
}

func (o *officer) info() officerInfo {
	i := officerInfo{ID: o.id, Name: o.name, Role: string(o.role), Password: o.password, PIN: o.pin,
		TOTP: totpText.EncodeToString(o.totp)}
	if o.auditorTOTP != nil {
		i.AuditorTOTP = totpText.EncodeToString(o.auditorTOTP)
	}
	return i
}

func (o *officer) sign(msg []byte) ([]byte, error) {
	digest := sha256.Sum256(msg)
	return ecdsa.SignASN1(rand.Reader, o.key, digest[:])
}

// newOfficers is one officer for every role, each with a certificate of the demo's DSC root.
func newOfficers(root authority) ([]*officer, error) {
	var out []*officer
	for _, o := range []officer{
		{id: "demo-admin", name: "Demo Super Admin", role: auth.SuperAdmin},
		{id: "demo-manager", name: "Demo Lab Manager", role: auth.LabManager},
		{id: "demo-auditor", name: "Demo Auditor", role: auth.Auditor},
		{id: "demo-io", name: "Demo Investigating Officer", role: auth.IO},
		{id: "demo-lead", name: "Demo Team Lead", role: auth.TeamLead},
		{id: "demo-analyst", name: "Demo Analyst", role: auth.Analyst},
	} {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return nil, err
		}
		o.password, o.pin = "Demo-"+secret()[:12], fmt.Sprintf("%06d", n)
		if o.key, err = newKey(); err != nil {
			return nil, err
		}
		if o.cert, err = certify(&x509.Certificate{Subject: pkix.Name{CommonName: o.name},
			KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment}, &root, o.key.Public(), nil); err != nil {
			return nil, err
		}
		out = append(out, &o)
	}
	return out, nil
}

// seeder calls the two servers. The first failure is kept and nothing is called after it.
type seeder struct {
	ctx       context.Context
	in        *installation
	transport *http.Transport
	year      int
	block     int64 // the newest block saved
	err       error
}

// page is one officer's browser at one server.
type page struct {
	s            *seeder
	o            *officer
	origin, csrf string
	client       *http.Client
}

func (s *seeder) page(o *officer, address string) *page {
	jar, err := cookiejar.New(nil)
	s.err = errors.Join(s.err, err)
	return &page{s: s, o: o, origin: "https://" + address, client: &http.Client{Jar: jar, Timeout: time.Minute, Transport: s.transport}}
}

// do sends one request and reads the answer into out, which may be nil.
func (p *page) do(method, path, contentType string, body []byte, out any) {
	if p.s.err != nil {
		return
	}
	err := func() error {
		req, err := http.NewRequestWithContext(p.s.ctx, method, p.origin+path, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Origin", p.origin)
		req.Header.Set("X-CSRF-Token", p.csrf)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		res, err := p.client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		answer, err := io.ReadAll(res.Body)
		if err != nil {
			return err
		}
		if res.StatusCode >= 300 {
			return fmt.Errorf("%d %s", res.StatusCode, answer)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(answer, out)
	}()
	if err != nil {
		p.s.err = fmt.Errorf("%s %s by %s: %w", method, path, p.o.id, err)
	}
}

func (p *page) post(path string, form, out any) {
	body, err := json.Marshal(form)
	p.s.err = errors.Join(p.s.err, err)
	p.do("POST", path, "application/json", body, out)
}

func (p *page) signed(msg []byte) ([][]byte, []byte) {
	sig, err := p.o.sign(msg)
	p.s.err = errors.Join(p.s.err, err)
	return [][]byte{p.o.cert.Raw, p.s.in.dscRoot.cert.Raw}, sig
}

type prepared struct {
	ID      string
	Content []byte
}

// commit is the signature over a prepared record, and saves it.
func (p *page) commit(path string, made prepared, form func(id string, chain [][]byte, sig []byte) any) {
	chain, sig := p.signed(made.Content)
	var saved struct {
		Block  int64
		Blocks []struct{ Block int64 }
	}
	p.post(path, form(made.ID, chain, sig), &saved)
	p.s.block = max(p.s.block, saved.Block)
	for _, b := range saved.Blocks {
		p.s.block = max(p.s.block, b.Block)
	}
}

func one(id string, chain [][]byte, sig []byte) any {
	return map[string]any{"id": id, "chain": chain, "signature": sig}
}

// act prepares, signs and saves one action on a case.
func (p *page) act(ref, action string, data any) {
	var made prepared
	p.post("/api/actions/prepare", map[string]any{"action": action, "case_ref": ref, "data": data}, &made)
	p.commit("/api/actions/commit", made, func(id string, chain [][]byte, sig []byte) any {
		return map[string]any{"actions": []any{one(id, chain, sig)}}
	})
}

// upload stores a made-up file and returns how a record names it.
func (p *page) upload(text string) map[string]any {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="demo.pdf"`}, "Content-Type": {"application/pdf"}})
	if err == nil {
		_, err = part.Write([]byte("%PDF-1.4\nDEMO, made up: " + text + "\n"))
	}
	p.s.err = errors.Join(p.s.err, err, form.Close())
	var stored struct{ SHA256 string }
	p.do("POST", "/api/files", form.FormDataContentType(), body.Bytes(), &stored)
	return map[string]any{"alg": "SHA-256", "sha256": stored.SHA256}
}

// setUp gives the officer a password and an authenticator at one server, and signs in there.
func (s *seeder) setUp(o *officer, address string, secretOf *[]byte) *page {
	p := s.page(o, address)
	var challenge struct {
		ID        string
		Challenge []byte
	}
	p.post("/api/setup/challenge", map[string]any{}, &challenge)
	chain, sig := p.signed(challenge.Challenge)
	var shown struct {
		SetupID string `json:"setup_id"`
		Secret  string
	}
	p.post("/api/setup/account", map[string]any{"id": challenge.ID, "user_id": o.id, "password": o.password,
		"chain": chain, "signature": sig}, &shown)
	key, err := totpText.DecodeString(shown.Secret)
	s.err = errors.Join(s.err, err)
	*secretOf = key
	// The code of the step before for the set-up and the present one for the sign-in, because no code works
	// twice. Not at the very end of a step, where the first would be too old on arrival.
	if left := 30 - time.Now().Unix()%30; left < 5 {
		s.err = errors.Join(s.err, pause(s.ctx, time.Duration(left)*time.Second))
	}
	p.post("/api/setup/account/confirm", map[string]any{"setup_id": shown.SetupID,
		"otp": auth.TOTPCode(key, time.Now().Add(-30*time.Second))}, nil)

	p.post("/api/sign-in/challenge", map[string]any{}, &challenge)
	chain, sig = p.signed(challenge.Challenge)
	p.post("/api/sign-in", map[string]any{"id": challenge.ID, "user_id": o.id, "password": o.password,
		"otp": auth.TOTPCode(key, time.Now()), "chain": chain, "signature": sig}, nil)
	var me struct {
		CSRF string `json:"csrf_token"`
	}
	p.do("GET", "/api/me", "", nil, &me)
	p.csrf = me.CSRF
	return p
}

// wait asks again until the answer is true.
func (s *seeder) wait(what string, ok func() (bool, error)) {
	if s.err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, time.Minute)
	defer cancel()
	for {
		done, err := ok()
		if err != nil {
			s.err = fmt.Errorf("%s: %w", what, err)
			return
		}
		if done {
			return
		}
		if err := pause(ctx, 500*time.Millisecond); err != nil {
			s.err = fmt.Errorf("%s: %w", what, err)
			return
		}
	}
}

// received waits until the Auditor has every record saved so far. It only reads the Auditor's database.
func (s *seeder) received() {
	if s.err != nil {
		return
	}
	conn, err := s.in.auditorDB.open("cms_auditor")
	if err != nil {
		s.err = err
		return
	}
	defer func() { s.err = errors.Join(s.err, conn.Close()) }()
	s.wait("the Auditor has the records", func() (bool, error) {
		var newest int64
		err := conn.QueryRowContext(s.ctx, `SELECT coalesce(max(n), 0) FROM public.blocks`).Scan(&newest)
		return newest >= s.block, err
	})
}

// seed makes the officers and four cases, and returns the case numbers by their state.
func (in *installation) seed(ctx context.Context) (map[string]string, error) {
	roots := x509.NewCertPool()
	roots.AddCert(in.ca.cert)
	s := &seeder{ctx: ctx, in: in, year: time.Now().In(time.FixedZone("IST", 5*3600+1800)).Year(),
		transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	defer s.transport.CloseIdleConnections()
	admin, manager, auditor, officerIO, lead, analyst := in.officers[0], in.officers[1], in.officers[2], in.officers[3], in.officers[4], in.officers[5]

	// Installation: the first Super Admin, Lab Manager and Auditor (installation guide, section 11).
	propose := func(by, whom *officer) string {
		p := s.page(by, mainAddr)
		var made prepared
		p.post("/api/setup/installation/prepare", map[string]any{"action": "user.proposed", "actor": by.id, "role": by.role,
			"record": map[string]any{"user_id": whom.id, "name": whom.name, "role": whom.role,
				"chain": [][]byte{whom.cert.Raw, in.dscRoot.cert.Raw}}}, &made)
		p.commit("/api/setup/installation/commit", made, one)
		return made.ID
	}
	confirm := func(by *officer, proposal string) {
		p := s.page(by, mainAddr)
		var made prepared
		p.post("/api/setup/installation/prepare", map[string]any{"action": "user.confirmed", "actor": by.id, "role": by.role,
			"proposal": proposal}, &made)
		p.commit("/api/setup/installation/commit", made, one)
	}
	ofAdmin, ofManager, ofAuditor := propose(admin, admin), propose(manager, manager), propose(admin, auditor)
	confirm(manager, ofAuditor)
	confirm(auditor, ofAdmin)
	confirm(auditor, ofManager)

	// The other users, each proposed and confirmed by two people.
	sa, lm := s.setUp(admin, mainAddr, &admin.totp), s.setUp(manager, mainAddr, &manager.totp)
	change := func(by *page, form map[string]any) string {
		var made prepared
		by.post("/api/users/changes/prepare", form, &made)
		by.commit("/api/users/changes/commit", made, one)
		return made.ID
	}
	for _, o := range []*officer{officerIO, lead, analyst} {
		id := change(sa, map[string]any{"action": "user.proposed", "record": map[string]any{"user_id": o.id, "name": o.name,
			"role": o.role, "chain": [][]byte{o.cert.Raw, in.dscRoot.cert.Raw}, "active": true}})
		change(lm, map[string]any{"action": "user.confirmed", "proposal": id})
	}
	io1, tl := s.setUp(officerIO, mainAddr, &officerIO.totp), s.setUp(lead, mainAddr, &lead.totp)
	an := s.setUp(analyst, mainAddr, &analyst.totp)
	s.setUp(auditor, mainAddr, &auditor.totp)
	// The Auditor server has accounts of its own, from its own copy of the records.
	s.received()
	au := s.setUp(auditor, auditorAddr, &auditor.auditorTOTP)

	cases := map[string]string{}
	for i, state := range []string{"registered", "examination", "released", "changed"} {
		cases[state] = fmt.Sprintf("%d/%d", 901+i, s.year)
		s.register(io1, cases[state])
	}
	for _, state := range []string{"examination", "released", "changed"} {
		ref := cases[state]
		lm.act(ref, "case.accepted", map[string]any{
			"checks":         map[string]any{"seals_intact": true, "documents_present": true, "condition_as_described": true},
			"handed_over_by": map[string]any{"name": "Demo constable"}, "received_by": map[string]any{"name": "Demo custodian"},
			"priority": "urgent", "items": []any{
				map[string]any{"mark": "M-1", "condition_arrived": condition(lm.upload(ref + " M-1 on arrival"))},
				map[string]any{"mark": "M-2", "condition_arrived": condition(lm.upload(ref + " M-2 on arrival"))}}})
	}
	for _, state := range []string{"examination", "released"} {
		ref := cases[state]
		tl.act(ref, "items.assigned", map[string]any{"items": []any{"M-1", "M-2"}, "assignments": []any{
			map[string]any{"mark": "M-1", "analyst": analyst.id}, map[string]any{"mark": "M-2", "analyst": analyst.id}}})
	}
	receive := func(ref, mark, seal string) {
		an.act(ref, "items.received", map[string]any{"items": []any{mark}, "handed_over_by": map[string]any{"name": "Demo custodian"},
			"receipts": []any{map[string]any{"mark": mark, "seal": map[string]any{"intact": true, "seen": seal, "registered": seal}}}})
	}
	image := func(ref, mark string) {
		file := an.upload(ref + " " + mark + " image")
		an.act(ref, "item.imaged", map[string]any{"items": []any{mark}, "imaged": file, "verified": file})
	}
	receive(cases["examination"], "M-1", "DEMO-S1")
	image(cases["examination"], "M-1")

	ref := cases["released"]
	var reports []any
	for i, mark := range []string{"M-1", "M-2"} {
		receive(ref, mark, fmt.Sprintf("DEMO-S%d", i+1))
		image(ref, mark)
		report := an.upload(ref + " " + mark + " report")
		an.act(ref, "report.signed", map[string]any{"items": []any{mark}, "reports": []any{map[string]any{"mark": mark,
			"report": report, "log": an.upload(ref + " " + mark + " tool log"), "tool": "Demo tool", "tool_version": "1.0"}}})
		reports = append(reports, map[string]any{"mark": mark, "report": report})
	}
	tl.act(ref, "review.approved", map[string]any{"items": reports})
	s.received()
	lm.act(ref, "report.released", map[string]any{"items": reports})

	// One record is changed behind the system's back, as somebody with the database superuser could.
	s.received()
	if s.err == nil {
		s.err = in.main.exec(ctx, "cms", "UPDATE cases SET offence = 'DEMO: this text was changed in the database' WHERE case_ref = '"+
			cases["changed"]+"'")
	}
	au.post("/api/checks/run", map[string]any{}, nil)
	s.wait("the hold of the changed case", func() (bool, error) {
		var shown struct {
			Incidents []struct {
				CaseRef string `json:"case_ref"`
			}
		}
		lm.do("GET", "/api/alerts", "", nil, &shown)
		for _, i := range shown.Incidents {
			if i.CaseRef == cases["changed"] {
				return true, s.err
			}
		}
		return false, s.err
	})
	for _, p := range []*page{sa, lm, io1, tl, an, au} {
		p.post("/api/sign-out", map[string]any{}, nil)
	}
	return cases, s.err
}

// register registers a made-up case with two items.
func (s *seeder) register(p *page, ref string) {
	photo := p.upload(ref + " photograph at seizure")
	letter := p.upload(ref + " request letter")
	now := time.Now().UTC().Truncate(time.Second)
	day := func(n int) string {
		return now.In(time.FixedZone("IST", 5*3600+1800)).AddDate(0, 0, n).Format(time.DateOnly)
	}
	item := func(mark, kind, seal string) map[string]any {
		return map[string]any{"mark": mark, "type": kind, "seal_no": seal,
			"seized_at": now.Add(-48 * time.Hour).Format(time.RFC3339), "seized_place": "Demo address", "seized_by": "Demo constable",
			"make": "Demo", "model": "Model " + mark, "serial_no": "DEMO-" + mark, "colour": "grey",
			"type_fields": map[string]any{}, "condition_seized": condition(photo), "lock_held": false}
	}
	phone := item("M-1", "mobile", "DEMO-S1")
	phone["imei"] = "490154203237518" // the example number of the standard
	number, _, _ := strings.Cut(ref, "/")
	data := map[string]any{
		"case": map[string]any{"registered_on": day(0), "unit": "DEMO unit", "offence": "DEMO: made-up offence",
			"exam_required": "DEMO: extract the chats", "fir": map[string]any{"no": number + "/DEMO", "date": day(-3)},
			"police_station": "DEMO police station", "sections": []any{"DEMO section"}, "court": "DEMO court",
			"pending_before_2024_07_01": false, "due_date": day(20), "due_reason": "DEMO court date",
			"priority_requested": "urgent", "priority_reason": "DEMO reason"},
		"documents": []any{map[string]any{"kind": "request_letter", "name": "DEMO request letter.pdf",
			"sha256": letter["sha256"], "alg": "SHA-256"}},
		"items": []any{phone, item("M-2", "storage_media", "DEMO-S2")},
	}
	p.act(ref, "case.registered", data)
}

func condition(photo map[string]any) map[string]any {
	return map[string]any{"power": "off", "isolation": "shielded_bag", "battery": 40, "sim_present": true,
		"card_present": false, "photographs": []any{photo}}
}
