package main

import "testing"

// The Auditor that serve runs checks the files of the configured folder (FR-AUD-07).
func TestNewAuditor_ChecksTheConfiguredStorage_FR_AUD_07(t *testing.T) {
	if got := newAuditor(config{Storage: "/mnt/evidence"}, nil, nil, nil).FilesDir; got != "/mnt/evidence" {
		t.Errorf("FilesDir = %q", got)
	}
}
