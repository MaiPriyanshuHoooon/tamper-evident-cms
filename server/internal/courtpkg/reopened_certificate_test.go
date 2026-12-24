package courtpkg_test

// M10 audit S3 (FR-WF-16, FR-CRT-02): the certificate alone says that the case was reopened, and which released
// version of each report is the current one.

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const notYet = "The amended report is not released."

func TestCertificate_SaysThatTheCaseIsReopenedAndWhichVersionIsCurrent_FR_WF_16_FR_CRT_02(t *testing.T) {
	t.Parallel()
	s := courttest.New(t)
	printed := func() string {
		return string(courttest.Unzip(t, s.Export(t, caseA))["certificate.txt"])
	}
	before := printed()
	for _, not := range []string{"reopened", "current"} {
		if strings.Contains(before, not) {
			t.Errorf("the certificate of a case that was never reopened says %q:\n%s", not, before)
		}
	}

	s.Reopen(t, caseA)
	tx, err := s.App.Begin()
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := ledger.CaseBlocks(context.Background(), tx, caseA)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var reopened ledger.Block
	for _, b := range blocks {
		if bytes.Contains(b.Envelope, []byte(`"action":"case.reopened"`)) {
			reopened = b
		}
	}
	e, err := ledger.ParseEnvelope(reopened.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	india := time.FixedZone("IST", 5*3600+1800)
	says := fmt.Sprintf("Reopened for an amended report: block %d of the case, %s IST, item M-1.", reopened.CaseSeq,
		e.SavedAt.In(india).Format("2006-01-02 15:04:05"))
	open := printed()
	for _, want := range []string{says, notYet, "item M-1, version 1, current", "item M-2, version 1, current"} {
		if !strings.Contains(open, want) {
			t.Errorf("while reopened the certificate lacks %q:\n%s", want, open)
		}
	}

	s.ReleaseAmended(t, caseA)
	after := printed()
	for _, want := range []string{says, "item M-1, version 1, replaced", "item M-1, version 2, current",
		"item M-2, version 1, current"} {
		if !strings.Contains(after, want) {
			t.Errorf("after the amended release the certificate lacks %q:\n%s", want, after)
		}
	}
	if strings.Contains(after, notYet) {
		t.Error("after the amended release the certificate still waits for it")
	}
	if !strings.Contains(after, audittest.RepSHA1) {
		t.Error("the replaced report is no longer named")
	}
}
