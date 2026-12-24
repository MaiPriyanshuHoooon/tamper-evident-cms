package signer_test

import (
	"bytes"
	"crypto/x509"
	"log"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
)

// ---- configuration ----

func TestSigner_NewRefusesUnsafeConfig_FR_SIG_04(t *testing.T) {
	good := signer.Config{
		Token: newFakeToken(t), Origin: cmsOrigin, Addr: addr, Now: time.Now,
		Open: func(string) error { return nil },
	}
	if _, err := signer.New(good); err != nil {
		t.Fatalf("New with a good config: %v", err)
	}
	for name, change := range map[string]func(*signer.Config){
		"no token":           func(c *signer.Config) { c.Token = nil },
		"no clock":           func(c *signer.Config) { c.Now = nil },
		"no window opener":   func(c *signer.Config) { c.Open = nil },
		"no origin":          func(c *signer.Config) { c.Origin = "" },
		"origin not https":   func(c *signer.Config) { c.Origin = "http://cms.lab.example" },
		"origin with path":   func(c *signer.Config) { c.Origin = cmsOrigin + "/app" },
		"origin with slash":  func(c *signer.Config) { c.Origin = cmsOrigin + "/" },
		"any origin":         func(c *signer.Config) { c.Origin = "*" },
		"no address":         func(c *signer.Config) { c.Addr = "" },
		"all interfaces":     func(c *signer.Config) { c.Addr = "0.0.0.0:47615" },
		"a network address":  func(c *signer.Config) { c.Addr = "192.168.1.20:47615" },
		"address, no port":   func(c *signer.Config) { c.Addr = "127.0.0.1" },
		"port only, any ifc": func(c *signer.Config) { c.Addr = ":47615" },
	} {
		c := good
		change(&c)
		if _, err := signer.New(c); err == nil {
			t.Errorf("%s: New accepted the config", name)
		}
	}
}

// ---- who may call ----

var foreignHosts = []string{
	"evil.example:47615", "cms.lab.example", "127.0.0.1.evil.example:47615",
	"127.0.0.1:80", "127.0.0.1", "localhost", "192.168.1.20:47615", "",
}

func TestSigner_ForeignHostRefused_FR_SIG_04(t *testing.T) {
	r := newRig(t)
	r.askPair(challenge())
	win := r.windowURL()
	opens := r.opens()
	for _, host := range foreignHosts {
		w := r.raw("POST", "http://"+addr+"/v1/pair", host, map[string]string{"Origin": cmsOrigin},
			strings.NewReader(`{"challenge":"`+b64(challenge())+`"}`))
		if w.Code != 403 {
			t.Errorf("pair with Host %q: status %d, want 403", host, w.Code)
		}
		w = r.raw("GET", win.String(), host, nil, nil)
		if w.Code != 403 || strings.Contains(w.Body.String(), holder) {
			t.Errorf("window with Host %q: status %d, want 403 and nothing shown", host, w.Code)
		}
	}
	if r.opens() != opens {
		t.Error("a refused call opened the window")
	}
}

func TestSigner_LocalhostHostAccepted_FR_SIG_04(t *testing.T) {
	r := newRig(t)
	w := r.raw("POST", "http://localhost:47615/v1/pair", "localhost:47615", map[string]string{"Origin": cmsOrigin},
		strings.NewReader(`{"challenge":"`+b64(challenge())+`"}`))
	if !ok(w) {
		t.Fatalf("pair on localhost: status %d: %s", w.Code, w.Body)
	}
}

var foreignOrigins = []string{
	"", "null", "http://cms.lab.example", "https://cms.lab.example.evil.example",
	"https://evil.example", "https://cms.lab.example:8443", cmsOrigin + "/", ownOrigin,
}

func TestSigner_ForeignOriginRefused_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	opens := r.opens()
	c := comment(t)
	for _, origin := range foreignOrigins {
		for _, call := range []struct{ method, path, body string }{
			{"POST", "/v1/pair", `{"challenge":"` + b64(challenge()) + `"}`},
			{"POST", "/v1/sign", `{"contents":["` + b64(c) + `"]}`},
			{"POST", "/v1/files", ""},
			{"POST", "/v1/end", ""},
		} {
			w := r.raw(call.method, "http://"+addr+call.path, addr, map[string]string{
				"Origin": origin, "Authorization": "Bearer " + r.bearer,
			}, strings.NewReader(call.body))
			if w.Code != 403 {
				t.Errorf("%s from %q: status %d, want 403", call.path, origin, w.Code)
			}
			if h := w.Header().Get("Access-Control-Allow-Origin"); h != "" {
				t.Errorf("%s from %q: Access-Control-Allow-Origin %q", call.path, origin, h)
			}
		}
		w := r.raw("OPTIONS", "http://"+addr+"/v1/sign", addr, map[string]string{
			"Origin": origin, "Access-Control-Request-Method": "POST",
		}, nil)
		if h := w.Header().Get("Access-Control-Allow-Origin"); h != "" {
			t.Errorf("preflight from %q: Access-Control-Allow-Origin %q", origin, h)
		}
	}
	if r.opens() != opens {
		t.Error("a refused call opened the window")
	}
	// None of them ended the sitting.
	r.askSign(c)
}

func TestSigner_CORSHeadersForTheCMSPageOnly_FR_SIG_04(t *testing.T) {
	r := newRig(t)
	w := r.raw("OPTIONS", "http://"+addr+"/v1/sign", addr, map[string]string{
		"Origin": cmsOrigin, "Access-Control-Request-Method": "POST",
		"Access-Control-Request-Headers": "authorization,content-type",
	}, nil)
	if !ok(w) || w.Header().Get("Access-Control-Allow-Origin") != cmsOrigin {
		t.Fatalf("preflight: status %d, headers %v", w.Code, w.Header())
	}
	allowed := strings.ToLower(w.Header().Get("Access-Control-Allow-Headers"))
	for _, h := range []string{"authorization", "content-type"} {
		if !strings.Contains(allowed, h) {
			t.Errorf("preflight does not allow the header %q: %q", h, allowed)
		}
	}
	w = r.page("POST", "/v1/pair", map[string]any{"challenge": challenge()})
	if w.Header().Get("Access-Control-Allow-Origin") != cmsOrigin {
		t.Errorf("answer: Access-Control-Allow-Origin %q", w.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestSigner_BearerRequired_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	id := r.askSign(comment(t))
	good := r.bearer
	for _, bearer := range []string{"", "x", good + "x", good[:len(good)-1]} {
		r.bearer = bearer
		for name, w := range map[string]int{
			"sign":          r.postSign(comment(t)).Code,
			"sign poll":     r.page("GET", "/v1/sign/"+id, nil).Code,
			"files":         r.page("POST", "/v1/files", nil).Code,
			"files poll":    r.page("GET", "/v1/files/x", nil).Code,
			"files content": r.page("GET", "/v1/files/x/content", nil).Code,
			"end":           r.page("POST", "/v1/end", nil).Code,
		} {
			if w != 401 {
				t.Errorf("bearer %d characters, %s: status %d, want 401", len(bearer), name, w)
			}
		}
	}
	if len(good) < 22 {
		t.Errorf("the bearer is only %d characters: it must be random and unguessable", len(good))
	}
	if len(r.tok.signatures()) != 1 { // the sign-in challenge only
		t.Error("something was signed")
	}
}

// ---- the window's own protection ----

func TestSigner_WindowAddressHasItsOwnSecret_FR_SIG_04(t *testing.T) {
	a, b := signedIn(t), signedIn(t)
	for _, r := range []*rig{a, b} {
		u := r.windowURL()
		if u.Scheme != "http" || u.Host != addr {
			t.Fatalf("window address %s://%s, want %s", u.Scheme, u.Host, ownOrigin)
		}
		if len(r.secret()) < 22 || r.secret() == r.bearer {
			t.Fatalf("window secret of %d characters; want a random one, not the bearer", len(r.secret()))
		}
	}
	if a.secret() == b.secret() {
		t.Fatal("two programs use the same window secret")
	}
}

func TestSigner_WindowWithoutSecretRefused_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	id := r.askSign(comment(t))
	for _, key := range []string{"", "wrong", r.bearer, r.secret()[1:], r.secret() + "x"} {
		u := r.windowURL()
		u.RawQuery = url.Values{"key": {key}}.Encode()
		w := r.raw("GET", u.String(), addr, nil, nil)
		if w.Code < 400 || strings.Contains(w.Body.String(), "318/2026") {
			t.Errorf("window with key of %d characters: status %d", len(key), w.Code)
		}
		w = r.raw("POST", u.String(), addr, map[string]string{
			"Origin": ownOrigin, "Content-Type": "application/x-www-form-urlencoded",
		}, strings.NewReader(url.Values{"do": {"confirm"}, "request": {id}}.Encode()))
		if w.Code < 400 {
			t.Errorf("click with key of %d characters: status %d", len(key), w.Code)
		}
	}
	r.notDone("sign", id)
	if len(r.tok.signatures()) != 1 {
		t.Fatal("signed without the window secret")
	}
}

func TestSigner_WindowClickNeedsOwnOrigin_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	id := r.askSign(comment(t))
	form := url.Values{"do": {"confirm"}, "request": {id}}.Encode()
	for _, origin := range []string{"", "null", cmsOrigin, "http://evil.example", "http://127.0.0.1:80", "https://" + addr} {
		w := r.raw("POST", r.windowURL().String(), addr, map[string]string{
			"Origin": origin, "Content-Type": "application/x-www-form-urlencoded",
		}, strings.NewReader(form))
		if w.Code != 403 {
			t.Errorf("click from %q: status %d, want 403", origin, w.Code)
		}
	}
	r.notDone("sign", id)
	// A link or an image can only GET: it changes nothing.
	u := r.windowURL()
	q := u.Query()
	q.Set("do", "confirm")
	q.Set("request", id)
	u.RawQuery = q.Encode()
	r.raw("GET", u.String(), addr, map[string]string{"Origin": ownOrigin}, nil)
	r.notDone("sign", id)
	if len(r.tok.signatures()) != 1 {
		t.Fatal("signed without the officer's click")
	}
}

// ---- pairing (sign-in) ----

func TestSigner_PairSignsTheChallengeAfterPINAndConfirm_FR_SIG_05(t *testing.T) {
	r := newRig(t)
	c := challenge()
	id := r.askPair(c)
	if r.opens() != 1 {
		t.Fatalf("window opened %d times, want 1", r.opens())
	}
	if a := r.poll("pair", id); a.State != "waiting" || a.Session != "" || len(a.Signature) != 0 {
		t.Fatalf("before the officer: state %q", a.State)
	}
	if len(r.tok.signatures()) != 0 {
		t.Fatal("signed before the officer confirmed")
	}
	page := r.window()
	if !asksPIN(page) || !strings.Contains(page, `type="password"`) {
		t.Fatal("the sign-in window has no PIN field")
	}
	if !strings.Contains(text(page), holder) || !strings.Contains(strings.ToLower(text(page)), "sign-in") {
		t.Fatal("the window does not say whose token it is and that sign-in asked for the PIN")
	}
	r.confirmPIN(id, pin)
	a := r.poll("pair", id)
	if a.State != "done" || a.Session == "" || len(a.Chain) != 1 {
		t.Fatalf("after confirm: state %q", a.State)
	}
	cert, err := x509.ParseCertificate(a.Chain[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.VerifySignature(cert, c, a.Signature); err != nil {
		t.Fatalf("the signature over the challenge does not verify: %v", err)
	}
}

func TestSigner_PairRefusesAChallengeThatCouldBeContent_FR_SIG_04(t *testing.T) {
	r := newRig(t)
	good := string(challenge())
	for name, c := range map[string][]byte{
		"ledger content":         comment(t),
		"starts with a brace":    []byte("{" + good),
		"empty":                  {},
		"random bytes":           bytes.Repeat([]byte{7}, 32),
		"no prefix":              []byte(strings.TrimPrefix(good, "cms-sign-in:v2:sign-in:"+cmsOrigin+":")),
		"other prefix":           []byte("cms-release:v1:" + strings.TrimPrefix(good, "cms-sign-in:v2:sign-in:"+cmsOrigin+":")),
		"too short":              []byte(good[:len(good)-2]),
		"too long":               []byte(good + "00"),
		"content after":          []byte(good + string(comment(t))),
		"upper case hex":         []byte("cms-sign-in:v2:sign-in:" + cmsOrigin + ":" + strings.Repeat("AB", 32)),
		"not hex":                []byte("cms-sign-in:v2:sign-in:" + cmsOrigin + ":" + strings.Repeat("zz", 32)),
		"newline after the hex":  []byte(good + "\n"),
		"prefix only, no random": []byte("cms-sign-in:v2:sign-in:" + cmsOrigin + ":"),
	} {
		w := r.page("POST", "/v1/pair", map[string]any{"challenge": c})
		if !refused(w) {
			t.Errorf("%s: status %d, want a refusal", name, w.Code)
		}
	}
	if w := r.page("POST", "/v1/pair", map[string]any{"challenge": "not base64!"}); !refused(w) {
		t.Errorf("bad base64: status %d", w.Code)
	}
	if r.opens() != 0 || len(r.tok.signatures()) != 0 {
		t.Fatalf("window opened %d times, %d signatures; want none", r.opens(), len(r.tok.signatures()))
	}
}

func TestSigner_PairAsksPINEvenIfTokenUnlocked_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	r.bearer = ""
	id := r.askPair(challenge())
	if !asksPIN(r.window()) {
		t.Fatal("a new sign-in does not ask for the PIN")
	}
	r.confirm(id)
	r.notDone("pair", id)
}

func TestSigner_PairCancelled_FR_SIG_05(t *testing.T) {
	r := newRig(t)
	id := r.askPair(challenge())
	r.cancel(id)
	if a := r.poll("pair", id); a.State != "cancelled" || a.Session != "" || len(a.Signature) != 0 {
		t.Fatalf("state %q", a.State)
	}
	r.confirmPIN(id, pin)
	r.notDone("pair", id)
	if len(r.tok.signatures()) != 0 {
		t.Fatal("signed a cancelled sign-in")
	}
}

func TestSigner_WrongPINShowsErrorAndSignsNothing_FR_SIG_05(t *testing.T) {
	r := newRig(t)
	id := r.askPair(challenge())
	page := r.confirmPIN(id, badPIN)
	if !strings.Contains(strings.ToLower(text(page)), "wrong pin") || !asksPIN(page) {
		t.Fatal("the window does not show the wrong PIN and ask again")
	}
	if strings.Contains(page, badPIN) {
		t.Fatal("the window echoes the PIN")
	}
	if a := r.poll("pair", id); a.State != "waiting" || a.Session != "" {
		t.Fatalf("state %q, want waiting", a.State)
	}
	if len(r.tok.signatures()) != 0 {
		t.Fatal("signed after a wrong PIN")
	}
	r.confirmPIN(id, pin) // the officer tries again
	if a := r.poll("pair", id); a.State != "done" {
		t.Fatalf("after the right PIN: state %q", a.State)
	}
}

func TestSigner_PINFromTheAddressIsIgnored_FR_SIG_05(t *testing.T) {
	r := newRig(t)
	id := r.askPair(challenge())
	u := r.windowURL()
	q := u.Query()
	q.Set("pin", pin)
	u.RawQuery = q.Encode()
	hdr := map[string]string{"Origin": ownOrigin, "Content-Type": "application/x-www-form-urlencoded"}
	r.raw("POST", u.String(), addr, hdr, strings.NewReader(url.Values{"do": {"confirm"}, "request": {id}}.Encode()))
	r.notDone("pair", id)
	if r.tok.isUnlocked() {
		t.Fatal("the token was unlocked with a PIN taken from the address")
	}
}

func TestSigner_NewSignInReplacesTheSitting_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	old := r.bearer
	r.signIn()
	if r.bearer == old {
		t.Fatal("the new sitting has the old bearer")
	}
	r.bearer = old
	if w := r.postSign(comment(t)); w.Code != 401 {
		t.Fatalf("old bearer: status %d, want 401", w.Code)
	}
}

func TestSigner_PINIsNeverLogged_FR_SIG_05(t *testing.T) {
	var logs bytes.Buffer
	oldSlog, oldOut, oldFlags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	log.SetOutput(&logs)
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = pw, pw
	done := make(chan []byte)
	go func() {
		var b bytes.Buffer
		b.ReadFrom(pr)
		done <- b.Bytes()
	}()
	t.Cleanup(func() {
		os.Stdout, os.Stderr = stdout, stderr
		slog.SetDefault(oldSlog)
		log.SetOutput(oldOut)
		log.SetFlags(oldFlags)
		pw.Close()
		logs.Write(<-done)
		for _, p := range []string{pin, badPIN} {
			if strings.Contains(logs.String(), p) {
				t.Error("the PIN was logged")
			}
		}
	})
	r := newRig(t)
	id := r.askPair(challenge())
	r.confirmPIN(id, badPIN)
	r.confirmPIN(id, pin)
	r.bearer = r.poll("pair", id).Session
	r.pass(31 * time.Minute)
	sid := r.askSign(comment(t))
	r.confirmPIN(sid, badPIN)
	r.confirmPIN(sid, pin)
}

// ---- idle lock, sign-out, token removal ----

func TestSigner_OneClickAfterSignInNoPIN_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	for range 3 {
		c := comment(t)
		id := r.askSign(c)
		page := r.window()
		if asksPIN(page) {
			t.Fatal("asked for the PIN again during the sitting")
		}
		for _, button := range []string{"Sign", "Cancel"} {
			if !strings.Contains(page, button) {
				t.Errorf("the window has no %q button", button)
			}
		}
		r.confirm(id)
		r.signed(id, c)
	}
	if r.tok.unlocks != 1 {
		t.Fatalf("Unlock called %d times, want 1", r.tok.unlocks)
	}
}

func TestSigner_IdleThirtyMinutesLocksAndKeepsTheSitting_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	r.pass(29*time.Minute + 59*time.Second)
	if !r.tok.isUnlocked() {
		t.Fatal("locked before 30 minutes")
	}
	r.pass(2 * time.Second)
	if r.tok.isUnlocked() {
		t.Fatal("not locked after 30 minutes idle")
	}
	c := comment(t)
	id := r.askSign(c) // the bearer still works
	if !asksPIN(r.window()) {
		t.Fatal("the window does not ask for the PIN after the idle lock")
	}
	r.confirm(id)
	r.notDone("sign", id)
	r.confirmPIN(id, badPIN)
	r.notDone("sign", id)
	r.confirmPIN(id, pin)
	r.signed(id, c)
}

func TestSigner_SignAndPickRestartTheIdleTime_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	file := writeFile(t, "a.bin", "abc")
	r.pass(20 * time.Minute)
	c := comment(t)
	id := r.askSign(c)
	r.confirm(id)
	r.pass(20 * time.Minute)
	if !r.tok.isUnlocked() {
		t.Fatal("a signature did not restart the 30 minutes")
	}
	r.pick(file)
	r.pass(20 * time.Minute)
	if !r.tok.isUnlocked() {
		t.Fatal("picking a file did not restart the 30 minutes")
	}
	r.pass(11 * time.Minute)
	if r.tok.isUnlocked() {
		t.Fatal("not locked 31 minutes after the last use")
	}
}

func TestSigner_PollingDoesNotCountAsUse_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	c := comment(t)
	id := r.askSign(c)
	r.confirm(id)
	for range 31 {
		r.pass(time.Minute)
		r.page("GET", "/v1/sign/"+id, nil)
	}
	if r.tok.isUnlocked() {
		t.Fatal("polling by the page kept the token unlocked")
	}
}

func TestSigner_SignOutLocksAndForgetsTheBearer_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	id := r.askSign(comment(t))
	if w := r.page("POST", "/v1/end", nil); !ok(w) {
		t.Fatalf("end: status %d", w.Code)
	}
	if r.tok.isUnlocked() {
		t.Fatal("sign-out did not lock the token")
	}
	for name, w := range map[string]int{
		"sign": r.postSign(comment(t)).Code, "poll": r.page("GET", "/v1/sign/"+id, nil).Code,
		"files": r.page("POST", "/v1/files", nil).Code,
	} {
		if w != 401 {
			t.Errorf("%s after sign-out: status %d, want 401", name, w)
		}
	}
	r.confirmPIN(id, pin)
	if len(r.tok.signatures()) != 1 {
		t.Fatal("a request from before sign-out was signed")
	}
}

func TestSigner_TokenRemovalEndsTheSitting_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	id := r.askSign(comment(t))
	r.tok.set(func() { r.tok.present, r.tok.unlocked = false, false })
	r.pass(time.Second)
	if w := r.postSign(comment(t)); w.Code != 401 {
		t.Fatalf("after removal: status %d, want 401", w.Code)
	}
	r.tok.set(func() { r.tok.present = true })
	r.pass(time.Second)
	if w := r.page("GET", "/v1/sign/"+id, nil); w.Code != 401 {
		t.Fatalf("after the token is put back: status %d, want 401", w.Code)
	}
	r.confirmPIN(id, pin)
	if len(r.tok.signatures()) != 1 {
		t.Fatal("a request from before the removal was signed")
	}
}

func TestSigner_TokenRemovedBeforeTheClickSignsNothing_FR_AUTH_05(t *testing.T) {
	r := signedIn(t)
	id := r.askSign(comment(t))
	r.tok.set(func() { r.tok.present, r.tok.unlocked = false, false })
	r.confirm(id) // before main's next tick
	r.notDone("sign", id)
}

// The token layer forgets the login if the token was taken out and put back
// between two ticks. The program then asks for the PIN.
func TestSigner_LockedTokenAsksPINAgain_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	r.tok.set(func() { r.tok.unlocked = false })
	c := comment(t)
	id := r.askSign(c)
	page := r.confirm(id)
	r.notDone("sign", id)
	if !asksPIN(page) {
		t.Fatal("the window does not ask for the PIN of a locked token")
	}
	r.confirmPIN(id, pin)
	r.signed(id, c)
}

// ---- pending requests ----

func TestSigner_OnlyOnePendingSignature_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	first := comment(t)
	id := r.askSign(first)
	opens := r.opens()
	if w := r.postSign(comment(t)); w.Code != 409 {
		t.Fatalf("second request: status %d, want 409", w.Code)
	}
	if r.opens() != opens {
		t.Error("the refused request opened the window")
	}
	r.confirm(id)
	r.signed(id, first)
	second := comment(t)
	id2 := r.askSign(second) // free again after it is done
	r.cancel(id2)
	r.askSign(comment(t)) // and after a cancel
}

func TestSigner_CancelGivesNoSignature_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	id := r.askSign(comment(t))
	r.cancel(id)
	if a := r.poll("sign", id); a.State != "cancelled" || len(a.Signatures) != 0 {
		t.Fatalf("state %q", a.State)
	}
	r.confirm(id)
	r.notDone("sign", id)
	if len(r.tok.signatures()) != 1 {
		t.Fatal("signed a cancelled request")
	}
}

func TestSigner_EachSignatureNeedsItsOwnClick_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	c := comment(t)
	id := r.askSign(c)
	if len(r.tok.signatures()) != 1 || r.poll("sign", id).State != "waiting" {
		t.Fatal("signed without a click")
	}
	r.confirm("no-such-request")
	r.confirm("")
	r.notDone("sign", id)
	done := make(chan struct{})
	form := url.Values{"do": {"confirm"}, "request": {id}}.Encode()
	target := r.windowURL().String()
	for range 8 { // a double click, or a form sent again
		go func() {
			defer func() { done <- struct{}{} }()
			r.raw("POST", target, addr, map[string]string{
				"Origin": ownOrigin, "Content-Type": "application/x-www-form-urlencoded",
			}, strings.NewReader(form))
		}()
	}
	for range 8 {
		<-done
	}
	r.signed(id, c)
	got := r.tok.signatures()
	if len(got) != 2 || !bytes.Equal(got[1], c) {
		t.Fatalf("%d signatures after the sign-in one, want exactly one over the content", len(got)-1)
	}
}

func TestSigner_PendingRequestsExpireAfterTenMinutes_FR_SIG_05(t *testing.T) {
	r := signedIn(t)
	c := comment(t)
	id := r.askSign(c)
	r.pass(9 * time.Minute)
	r.confirm(id)
	r.signed(id, c)

	id = r.askSign(comment(t))
	r.pass(10*time.Minute + time.Second)
	r.confirm(id)
	r.notDone("sign", id)
	if len(r.tok.signatures()) != 2 {
		t.Fatal("signed an expired request")
	}
	r.askSign(comment(t)) // an expired request does not block the next one

	p := newRig(t)
	pid := p.askPair(challenge())
	p.pass(10*time.Minute + time.Second)
	p.confirmPIN(pid, pin)
	p.notDone("pair", pid)
	if len(p.tok.signatures()) != 0 {
		t.Fatal("signed an expired sign-in")
	}
}

// ---- size limits ----

func TestSigner_BodySizeLimits_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	huge := content(t, "item.not_examined", "prao", "318/2026", map[string]any{"reason": strings.Repeat("a", 32<<20)})
	if w := r.postSign(huge); !refused(w) {
		t.Errorf("32 MiB of content: status %d, want a refusal", w.Code)
	}
	if w := r.page("POST", "/v1/pair", map[string]any{"challenge": bytes.Repeat([]byte{'a'}, 32<<20)}); !refused(w) {
		t.Errorf("32 MiB challenge: status %d", w.Code)
	}
	id := r.askSign(comment(t))
	w := r.post(url.Values{"do": {"confirm"}, "request": {id}, "filler": {strings.Repeat("a", 32<<20)}})
	if !refused(w) {
		t.Errorf("32 MiB click: status %d, want a refusal", w.Code)
	}
	r.notDone("sign", id)
}
