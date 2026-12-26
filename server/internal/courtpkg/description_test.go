package courtpkg_test

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

// FR-CRT-04: the documents for the court describe the record in these words and claim nothing more.
func TestPackage_DescribesTheRecordInTheApprovedWordsAndClaimsNoMore_FR_CRT_04(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	f := courttest.Unzip(t, s.Export(t, caseA))
	const words = "hash-chained, add-only ledger with an independent auditor"
	for _, name := range []string{"certificate.txt", "README.txt"} {
		if !strings.Contains(strings.ToLower(string(f[name])), words) {
			t.Errorf("%s does not describe the record as a %q:\n%s", name, words, f[name])
		}
	}
	for _, name := range f.Names("") {
		if !strings.HasSuffix(name, ".txt") {
			continue
		}
		text := strings.ToLower(string(f[name]))
		for _, claim := range []string{"tamper-proof", "tamperproof", "blockchain", "cannot be changed", "cannot be altered", "unhackable"} {
			if strings.Contains(text, claim) {
				t.Errorf("%s claims %q", name, claim)
			}
		}
	}
}
