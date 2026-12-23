package main

import (
	"encoding/json"
	"testing"
)

// The entry "second_storage" of the configuration is the folder that the Auditor watches as the second
// write-once store (NFR-AVL-02).
func TestNewAuditor_ChecksTheConfiguredSecondStorage_NFR_AVL_02(t *testing.T) {
	var c config
	if err := json.Unmarshal([]byte(`{"storage":"/mnt/evidence","second_storage":"/mnt/evidence2"}`), &c); err != nil {
		t.Fatal(err)
	}
	if got := newAuditor(c, nil, nil, nil).SecondDir; got != "/mnt/evidence2" {
		t.Errorf("SecondDir = %q", got)
	}
}
