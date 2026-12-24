package courtpkg_test

import (
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

// A list of cancelled DSCs issued before the blocks were saved, but loaded afterwards, does not stop the export
// (REVIEW.md D-62). The package holds the list; what cms-verify says of it is REVIEW.md Q30.
func TestExport_ALaterListDoesNotStopTheExport_FR_CRT_01(t *testing.T) {
	s := courttest.New(t)
	audittest.StoreList(t, s.Super, s.PKI.List(audittest.Time.Add(-30*time.Minute),
		s.PKI.Revoked(audittest.AN.Cert, audittest.Time.Add(-2*time.Hour))))
	s.Export(t, courttest.CaseA)
}
