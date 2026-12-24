package auditor

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/api"
)

// M6 audit A10: the Auditor's cookie is bound to its host too, and its name differs from the main server's, since
// two ports of one host share their cookies.
func TestPageCookie_IsBoundToTheHostAndItsOwn_M6_A10(t *testing.T) {
	if !strings.HasPrefix(pageCookie, "__Host-") || pageCookie == api.CookieName {
		t.Fatalf("cookie names %q and %q", pageCookie, api.CookieName)
	}
}
