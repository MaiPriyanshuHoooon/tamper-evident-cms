# ADR-048: The demo is a separate program, with its own software tokens and its own copy of the pages

**Status:** Proposed 2026-12-26

## Context
A person who wants to see the system needs two servers, two databases, certificates and a DSC token for each officer (D-80, F10.9). The signing program, `cms-signer`, takes only PKCS#11 drivers. The demo must not make any installed program weaker, and must not be usable as an installation.

## Decision
- The demo is its own program, `server/internal/demo`, started with `make demo`. `make release` does not build it.
- It runs `cms-server` and `cms-auditor` as they are, and the signing program's own package with a software token in place of the driver. `cms-signer` is not changed. No installed program can take a software token.
- Everything secret (certificate authority, officers' keys, passwords, PINs) is made new at each start. The keys of the officers stay in memory.
- It makes its own two PostgreSQL databases in one new folder. It listens on this computer only.
- It refuses to start where an installation's folders exist, and removes only a folder that carries its own mark.
- A demo page of its own holds the tokens and shows the codes.
- The band "DEMO" is put into the demo's own copy of the built pages and into the signing window. The web app and the servers have no demo setting.
- The band has the button **Fill with demo details** (F10.10, 2026-12-30). Its script is part of the demo's program and is put into the demo's copy of the pages only. The demo's signing program picks the made-up file through its own window, as an officer would.

## Consequences
- The demo cannot show a real token or the signing program's installation.
- Every account on the same computer can open the demo's page and read its made-up passwords and codes. The demo is for one person's computer and holds nothing real.
- The demo's test uses fixed ports, so two cannot run on one computer at once.

## Alternatives rejected
- SoftHSM as the token: more packages to install, not the same on Linux and macOS, and one officer's token at a time still has to be managed by hand.
- A software token built into `cms-signer`, or a `demo` setting in the servers: it would put a way round the DSC into an installed program.
- Container images: ruled out for this feature.
- A new setting for the organisation's name: a change to installed programs for the demo's sake.
