package auditor_test

// F8.6 (FR-SIG-03, FR-AUD-11, FR-WF-09; SDS §3.6 checks 4 and 5, §10.3): the Auditor's judging of the block
// "revocation.imported". It has no case, and two DSC signatures over the same bytes: the Super Admin (the actor)
// first, then a Lab Manager. Data: {"alg","sha256","issuer","number","this_update","next_update"}. The Auditor
// takes its own copy of the list from its own folder, so it may not hold the named list yet: the block is still
// taken.
//
// The Auditor's own recorded step for its list, on its own pages, is not part of these tests.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func importedData() map[string]any {
	return map[string]any{"alg": "SHA-256", "sha256": strings.Repeat("ab", 32), "issuer": "CN=Auditor Test Root",
		"number": "2", "this_update": "2026-12-15T09:30:00Z", "next_update": "2026-12-22T09:30:00Z"}
}

// receiveImport gives a new Auditor the chain's first users and then the block that s makes.
func receiveImport(t *testing.T, s func(*audittest.Chain) ledger.Signed) (ledger.Receipt, error) {
	t.Helper()
	ctx := context.Background()
	p := audittest.NewPKI(t)
	c := audittest.NewChainWith(t, p)
	c.AddUser(audittest.IO)
	c.AddUser(audittest.TL)
	url, admin := audittest.NewDB(t)
	audittest.StoreList(t, admin, p.CRL)
	clock := &audittest.Clock{T: audittest.Time}
	a := auditor.New(dbtest.As(t, url, "cms_auditor"), audittest.Key(t), clock.Now, p.Pool)
	for _, b := range c.Blocks {
		if _, err := a.Receive(ctx, b.Envelope, clock.T); err != nil {
			t.Fatalf("fixture: block %d: %v", b.N, err)
		}
	}
	return a.Receive(ctx, c.Push(s(c)).Envelope, clock.T)
}

func TestReceive_TheImportOfARevocationListBySuperAdminAndLabManagerIsTaken_FR_SIG_03(t *testing.T) {
	t.Parallel()
	r, err := receiveImport(t, func(c *audittest.Chain) ledger.Signed {
		return c.DSC(audittest.SA, "", "revocation.imported", importedData(), audittest.LM)
	})
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if len(r.Sig) == 0 || r.CaseRef != "" {
		t.Errorf("receipt %+v", r)
	}
}

func TestReceive_AnImportOfARevocationListByTheWrongPersonsIsRefused_FR_AUD_11_FR_SIG_03(t *testing.T) {
	t.Parallel()
	for name, s := range map[string]func(*audittest.Chain) ledger.Signed{
		"one person": func(c *audittest.Chain) ledger.Signed {
			return c.DSC(audittest.SA, "", "revocation.imported", importedData())
		},
		"the same person twice": func(c *audittest.Chain) ledger.Signed {
			return c.DSC(audittest.SA, "", "revocation.imported", importedData(), audittest.SA)
		},
		"the other order": func(c *audittest.Chain) ledger.Signed {
			return c.DSC(audittest.LM, "", "revocation.imported", importedData(), audittest.SA)
		},
		"two case officers": func(c *audittest.Chain) ledger.Signed {
			return c.DSC(audittest.IO, "", "revocation.imported", importedData(), audittest.TL)
		},
		"Super Admin and a case officer": func(c *audittest.Chain) ledger.Signed {
			return c.DSC(audittest.SA, "", "revocation.imported", importedData(), audittest.IO)
		},
		"a session action": func(c *audittest.Chain) ledger.Signed {
			return c.Session(audittest.SA, "", "revocation.imported", importedData())
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := receiveImport(t, s); !errors.Is(err, auditor.ErrRefused) {
				t.Errorf("Receive = %v, want a refusal", err)
			}
		})
	}
}
