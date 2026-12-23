package main_test

// The nightly runs (NFR-AVL-01, NFR-AVL-02, FR-ADM-05): systemd timers, shipped with the release in
// deploy/systemd/ and carried to dist/systemd/ by `make release`. No scheduler of our own.
//
//	Server 1:        cms-backup.{service,timer}, cms-filecopy.{service,timer}
//	Auditor server:  cms-auditor-backup.{service,timer}
//
// A run that fails ends with a non-zero exit code, which systemd records as a failed unit (journalctl); nothing
// in the unit hides it. A run missed because the server was off is made at the next start (Persistent=true).
// Nothing removes old backups.

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// unit is the entries of a unit file by "Section.Key".
func unit(t *testing.T, name string) map[string][]string {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "..", "deploy", "systemd", name))
	if err != nil {
		t.Fatalf("the unit is not in the repository: %v", err)
	}
	defer f.Close()
	out := map[string][]string{}
	section := ""
	for s := bufio.NewScanner(f); s.Scan(); {
		line := strings.TrimSpace(s.Text())
		switch {
		case line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";"):
		case strings.HasPrefix(line, "["):
			section = strings.Trim(line, "[]")
		default:
			k, v, found := strings.Cut(line, "=")
			if !found {
				t.Fatalf("%s: line %q", name, line)
			}
			out[section+"."+k] = append(out[section+"."+k], v)
		}
	}
	return out
}

func one(t *testing.T, name string, u map[string][]string, key, want string) {
	t.Helper()
	if got := u[key]; len(got) != 1 || got[0] != want {
		t.Errorf("%s: %s is %q, want %q", name, key, got, want)
	}
}

func TestUnits_TheNightlyRunsAreTimersInTheRelease_NFR_AVL_01(t *testing.T) {
	daily := regexp.MustCompile(`^(daily|\*-\*-\* \d\d:\d\d(:\d\d)?)$`)
	for name, want := range map[string]struct{ user, exec string }{
		"cms-backup":         {"cms-backup", "/opt/cms/cms-server backup -config /etc/cms-backup/backup.json"},
		"cms-filecopy":       {"cms-backup", "/opt/cms/cms-server filecopy -config /etc/cms-backup/filecopy.json"},
		"cms-auditor-backup": {"cms-auditor-backup", "/opt/cms/cms-auditor backup -config /etc/cms-auditor-backup/backup.json"},
	} {
		t.Run(name, func(t *testing.T) {
			service := unit(t, name+".service")
			one(t, name, service, "Service.Type", "oneshot")
			one(t, name, service, "Service.User", want.user)
			one(t, name, service, "Service.ExecStart", want.exec) // no "-" before it: a failure is a failure
			one(t, name, service, "Service.NoNewPrivileges", "yes")
			for _, k := range []string{"Service.ExecStartPre", "Service.ExecStartPost", "Service.ExecStopPost", "Service.SuccessExitStatus"} {
				if got := service[k]; len(got) != 0 {
					t.Errorf("%s: %s=%q", name, k, got)
				}
			}
			timer := unit(t, name+".timer")
			if got := timer["Timer.OnCalendar"]; len(got) != 1 || !daily.MatchString(got[0]) {
				t.Errorf("%s: OnCalendar %q, want once a day", name, got)
			}
			one(t, name, timer, "Timer.Persistent", "true")
			one(t, name, timer, "Install.WantedBy", "timers.target")
		})
	}
}

func TestUnits_AreCarriedInTheRelease_NFR_AVL_01(t *testing.T) {
	cmd := exec.Command("make", "-n", "release")
	cmd.Dir = filepath.Join("..", "..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n release: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "deploy/systemd") {
		t.Errorf("make release does not carry deploy/systemd:\n%s", out)
	}
}
