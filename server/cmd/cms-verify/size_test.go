package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// Zeros pack to almost nothing: a part that is larger than a block of the ledger can be is refused by its listed
// size, and nothing of the file is unpacked after that.
func TestVerify_APartThatIsTooLargeIsRefusedBeforeItIsUnpacked_FR_VER_01(t *testing.T) {
	for name, size := range map[string]int{
		"blocks/000001.json": ledger.MaxEnvelopeBytes + 1, "users/000001.json": ledger.MaxEnvelopeBytes + 1,
		"receipts/000001.json": 1 << 20, "receipts/000001.sig": 1 << 20, "certificates/x.cer": 1 << 20,
		"statement.sig": 1 << 20, "checkpoint.json": 1 << 20, "auditor.pem": 1 << 20,
	} {
		var out bytes.Buffer
		z := zip.NewWriter(&out)
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(make([]byte, size)); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		// Bytes in front make the ZIP file one that the system does not write, which would be said after unpacking.
		p := filepath.Join(t.TempDir(), "x.zip")
		if err := os.WriteFile(p, append([]byte("x"), out.Bytes()...), 0o600); err != nil {
			t.Fatal(err)
		}
		pkg, err := open(p)
		if err != nil {
			t.Fatal(err)
		}
		if len(pkg.faults) != 1 || pkg.faults[0].name != name || !strings.Contains(pkg.faults[0].what, "too large") {
			t.Errorf("%s: faults %+v, want this part refused and nothing unpacked", name, pkg.faults)
		}
		if _, err := pkg.read(name); err == nil {
			t.Errorf("%s: it is read all the same", name)
		}
		pkg.close()
	}
}

func TestVerify_TooMuchInAllIsRefusedOnce_FR_VER_01(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "blocks"), 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range 600 { // 600 files of 2 MiB, without their bytes on disk
		p := filepath.Join(dir, "blocks", strings.Repeat("0", 3)+string(rune('a'+i/26))+string(rune('a'+i%26))+".json")
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(ledger.MaxEnvelopeBytes); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	pkg, err := open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkg.faults) != 1 || !strings.Contains(pkg.faults[0].what, "too much") {
		t.Errorf("faults %+v, want one", pkg.faults)
	}
	if got := len(pkg.files); got != maxParts/ledger.MaxEnvelopeBytes {
		t.Errorf("%d parts are taken, want %d", got, maxParts/ledger.MaxEnvelopeBytes)
	}
}
