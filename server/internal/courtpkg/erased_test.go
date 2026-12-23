package courtpkg_test

// F11.2 (FR-RET-02, FR-CRT-01, FR-CRT-02): the record and the fingerprints of an erased case stay, so its court
// package can still be made. It holds no file of the case and says that the files were erased, on what ground.

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

func TestExport_OfAnErasedCaseHasTheRecordAndNoFile_FR_RET_02_FR_CRT_01(t *testing.T) {
	t.Parallel()
	for name, removed := range map[string]bool{"files removed": true, "ordered, files not yet removed": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := courttest.New(t)
			s.OrderErasure(t, caseA)
			if removed {
				s.OrderErasure(t, caseB)
				s.RemoveErased(t)
			}
			f := courttest.Unzip(t, s.Export(t, caseA))
			if got := f.Names("files/"); len(got) != 0 {
				t.Errorf("files/ = %v, want no file of an erased case", got)
			}
			if got, want := len(f.Names("blocks/")), len(caseBlocks(s, caseA)); got <= want {
				// the chain of the fixture does not hold the two blocks added by the workflow
				t.Errorf("%d block files, want the %d of the fixture and the closing and erasure blocks", got, want)
			}
			for _, part := range []string{"certificate.txt", "timeline.txt"} {
				text := strings.ToLower(string(f[part]))
				if !strings.Contains(text, "erase") || !strings.Contains(string(f[part]), courttest.OrderNo) {
					t.Errorf("%s does not say that the files were erased on order %s:\n%s", part, courttest.OrderNo, f[part])
				}
			}
			if !strings.Contains(strings.ToLower(string(f["certificate.txt"])), audittest.RepSHA1) {
				t.Error("certificate.txt no longer has the fingerprint of the released report")
			}
		})
	}
}
