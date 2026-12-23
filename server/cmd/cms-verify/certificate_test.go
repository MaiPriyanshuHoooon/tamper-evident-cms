package main

// F8.4 (FR-CRT-02, FR-CRT-05, FR-VER-01; ADR-028): cms-verify writes certificate.txt again from the signed blocks
// and compares it, like the other texts. A package without it is not whole.

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestVerify_AChangedOrMissingCertificateFails_FR_CRT_02_FR_VER_01(t *testing.T) {
	t.Parallel()
	x := export(t)
	if len(x.f["certificate.txt"]) == 0 {
		t.Fatal("no certificate.txt in the package")
	}
	for what, change := range map[string]func(courttest.Files){
		"another law": func(f courttest.Files) {
			f["certificate.txt"] = []byte(strings.Replace(string(f["certificate.txt"]), "63(4)", "65B", 1))
		},
		"a box ticked": func(f courttest.Files) {
			f["certificate.txt"] = []byte(strings.Replace(string(f["certificate.txt"]), "[ ] Owned", "[x] Owned", 1))
		},
		"one line added": func(f courttest.Files) {
			f["certificate.txt"] = append(append([]byte{}, f["certificate.txt"]...), "Signed.\n"...)
		},
		"removed": func(f courttest.Files) { delete(f, "certificate.txt") },
	} {
		x.fails(t, what, change, "certificate.txt")
	}
}
