# ADR-005: Recorded access gateway for all admin access

**Status:** Accepted, 2026-12-09

## Decision
- **Only route in:** Super Admin and Database Admin reach servers and the database only through an access gateway (bastion / privileged-access tool). The firewall blocks direct logins.
- **Recording:** the gateway records each session and each command, and copies the record to the Auditor server at the same moment. Admins cannot turn the recording off.
- **Placement:** in hardware Option 1 it runs on Server 1. In Options 2 and 3 it runs on host 2 or its own small server.

## Consequences
- A direct database edit is always attributable to a named person.
- **Tool choice in B4:** an open-source bastion or a script-based SSH and psql session recorder. Decided by its own ADR.
