package main_test

// NFR-SEC: the services and the nightly jobs hold only the rights that they use. The gateway's sshd is left out: it
// runs as root and starts sudo, which these settings would stop.

import (
	"strings"
	"testing"
)

func TestUnits_HoldOnlyTheRightsTheyUse(t *testing.T) {
	// The programs that listen may bind a port below 1024: the site's drop-in for port 443 gives that one right
	// (installation guide, section 10.3), which the bounding set must not take away. Every other unit holds none.
	for name, bounding := range map[string]string{
		"cms-server": "CAP_NET_BIND_SERVICE", "cms-auditor": "CAP_NET_BIND_SERVICE",
		"cms-dblog": "", "cms-gatewaylog": "", "cms-backup": "", "cms-filecopy": "", "cms-auditor-backup": "",
	} {
		t.Run(name, func(t *testing.T) {
			u := unit(t, name+".service")
			one(t, name, u, "Service.CapabilityBoundingSet", bounding)
			one(t, name, u, "Service.RestrictAddressFamilies", "AF_UNIX AF_INET AF_INET6")
			one(t, name, u, "Service.ProtectSystem", "strict")
			for _, k := range []string{"NoNewPrivileges", "ProtectHome", "PrivateTmp", "PrivateDevices",
				"ProtectKernelTunables", "ProtectKernelModules", "ProtectKernelLogs", "ProtectControlGroups",
				"ProtectClock", "ProtectHostname", "RestrictNamespaces", "RestrictRealtime", "RestrictSUIDSGID",
				"LockPersonality"} {
				one(t, name, u, "Service."+k, "yes")
			}
			// The unit gives no right: the drop-in of the site does.
			if got := u["Service.AmbientCapabilities"]; len(got) != 0 {
				t.Errorf("%s: AmbientCapabilities=%s", name, strings.Join(got, " "))
			}
		})
	}
}
