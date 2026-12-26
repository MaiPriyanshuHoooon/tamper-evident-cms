# 75. A demo that cannot become the real system

## The problem
- A demo must be easy: no real token, no setting up.
- An easy way in is dangerous if it is part of the real program.

## The idea
- Keep every shortcut in a program that is never installed.
- The real programs have no demo setting, so none can be switched on by mistake.
- The demo uses the real programs from outside, through the same pages and requests as officers.

## In this system
- The software token is in the demo's own program. `cms-signer` still needs a PKCS#11 driver.
- Keys, passwords and PINs are made new at each start and removed at the stop.
- The one changed record is changed in the demo's database, past the system. The Auditor finds it, as it would in an installation.
