package api_test

// M6 audit A6: the challenge of a set-up names that purpose and this server.

import (
	"regexp"
	"testing"
)

func TestSetupChallenge_NamesItsPurposeAndThisServer_M6_A6(t *testing.T) {
	e := newSetupEnv(t)
	c := e.challengeFrom("/api/setup/challenge")
	if !regexp.MustCompile(`^cms-sign-in:v2:set-up:` + regexp.QuoteMeta(origin) + `:[0-9a-f]{64}$`).Match(c.raw) {
		t.Fatalf("challenge %q", c.raw)
	}
}
