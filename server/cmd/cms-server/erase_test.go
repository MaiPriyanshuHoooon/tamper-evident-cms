package main_test

// F11.2 (FR-RET-02): the files of erased cases are removed by a command of its own, run after the order and again
// after a stopped run. What it removes is pinned in internal/erasuretest.
//
//	cms-server erase -config <file>     the configuration of serve; exit code 0 only when nothing is left to remove

import (
	"strings"
	"testing"
)

func TestErase_IsACommandOfTheMainServer_FR_RET_02(t *testing.T) {
	code, out := runEnv(t, nil, "", "erase")
	if code == 0 || !strings.Contains(out, "cms-server erase -config <file>") {
		t.Errorf("exit code %d, want a refusal that shows how erase is run:\n%s", code, out)
	}
}
