package api_test

// M6 audit A10: a cookie whose name begins with __Host- can be set only by this host itself, over TLS, for all
// paths and with no Domain; so no other site under the same parent name can put a session here.

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
)

func TestSessionCookie_CanBeSetOnlyByThisHost_M6_A10(t *testing.T) {
	e := newSignInEnv(t)
	c := e.sessionCookie()
	if !strings.HasPrefix(c.Name, "__Host-") || !c.Secure || c.Path != "/" || c.Domain != "" {
		t.Fatalf("cookie %s: secure %v, path %q, domain %q", c.Name, c.Secure, c.Path, c.Domain)
	}
	if c.Name != api.CookieName {
		t.Errorf("cookie name %q, want %q", c.Name, api.CookieName)
	}
}
