# ADR-053: Our own small program sets up the officers' Windows computers

**Status:** Proposed 2026-12-26

## Context
Each officer's computer needs the signing program, its settings, the laboratory's certificate, a browser setting and the reports folder (installation guide §12). Done by hand it is slow and easy to get wrong. The signing program did not start by itself (D-80, F10.8).

## Decision
- `cms-setup.exe`, our own Go program, delivered in `dist/windows/` with `cms-signer.exe` and a list of their SHA-256 fingerprints (`make release-windows`). Standard library only; it calls Windows's own `reg.exe` and `certutil.exe`.
- The IT staff write one settings file, `station.json`, and carry it with the certificate and the Auditor's public key. It holds no secret. A file with a private key, or a setting that is not known, is refused.
- `install` first checks the settings and the programs against the list, then copies them to `C:\Program Files\CMS Signing Program`. The folder is fixed: only an administrator can change what is there. No rights are changed.
- It adds the certificate to the computer's trusted roots, adds the CMS address to `LoopbackNetworkAllowedForUrls` of Chrome and Edge beside what is there, and sets `cms-setup.exe start` to run when anybody signs in to Windows. Before it first trusts the certificate it shows its owner and SHA-256 and waits for a typed `yes`: the media could have been exchanged, the signed release paper did not travel with them.
- `start` makes `CMS Reports` in the Documents folder of that account and runs the signing program with the settings. The program's console window stays open.
- It writes down what it added. `remove` takes out that and nothing else. The officers' reports folders stay.
- It can be run again. It changes no PowerShell execution policy and uses no network.

## Consequences
- The set-up and the start are one program. There is nothing to configure per officer.
- The list of fingerprints comes on the same media as the programs. It finds a damaged or mixed-up copy, not somebody who replaces both. The programs are not signed for Windows, so Windows may warn before it runs them.
- The signing program also starts for accounts that are not officers. It does nothing without a token.
- Building `cms-signer.exe` needs MinGW-w64, so it is a target of its own and `make release` is unchanged.
- **Never run on Windows.** The logic is tested against stand-ins for `reg.exe` and `certutil.exe`.

## Alternatives rejected
- A PowerShell script: running it often needs the execution policy changed or bypassed, and it could not be tested here.
- An installer tool (MSI, NSIS, Inno Setup): a new dependency of the build for a few files and settings.
- A Windows service: it runs outside the officer's session, so it could not open the officer's window or folder.
- Setting the policy and the start per account: the officer would need rights to do it, and could undo it.
