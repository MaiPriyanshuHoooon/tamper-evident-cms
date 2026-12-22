package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The nightly file check needs the evidence storage, so the Auditor is not started without it (FR-AUD-07).
func TestReadConfig_TheStorageFolderIsRequired_FR_AUD_07(t *testing.T) {
	full := map[string]any{
		"listen": "127.0.0.1:8443", "database": "postgres://cms_auditor@localhost/aud", "signing_key": "k", "tls_cert": "c",
		"tls_key": "k", "main_fingerprint": "00", "roots": "r", "crl_dir": "d",
		"main_database":   "postgres://cms_auditor_ro@main/cms?sslmode=verify-full",
		"auditor_address": "10.0.0.2", "admins": map[string]string{}, "storage": "/mnt/evidence",
	}
	read := func() error {
		raw, err := json.Marshal(full)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(t.TempDir(), "auditor.json")
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err = readConfig(p)
		return err
	}
	if err := read(); err != nil {
		t.Fatalf("a full configuration: %v", err)
	}
	delete(full, "storage")
	if read() == nil {
		t.Error("a configuration without storage is taken")
	}
}
