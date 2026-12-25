# ADR-044: The QR code of the authenticator key is drawn in the page with a small library
**Status:** Proposed 2026-12-25

## Context
- An officer typed the key of the authenticator device by hand. The owner asked for a QR code as well (Q24), and allowed a library or own code.
- The key must not leave the page. The page's Content-Security-Policy allows no outside script, no `eval` and no outside picture.
- A QR code needs error-correction arithmetic, masks and size tables. Own code for this would be long and easy to get subtly wrong.

## Decision
- Use `qrcode-generator` 2.0.4 (Kazuhiko Arase, MIT licence, no dependencies), pinned to this exact version. The lock file holds its fingerprint.
- Only its layout of dark and light squares is used. The page draws them itself as an SVG. No picture address, `data:` URL or HTML string of the library is used.
- The text is the `otpauth://totp/` address that the server sends, unchanged, so the parameters are the server's. Error correction level M.
- The typed key stays as the second way.

## Not chosen
- A picture made by the server: the key would travel as a picture, and the server would need a library.
- Own encoder: more code to maintain than the whole feature.
- `uqr` (still 0.x), `lean-qr` and `qr`: also suitable; the chosen one is the oldest and most widely used.

## Consequences
- One more run-time dependency in the web pages. Its source was read for this version: no network call, no `eval`, no storage.
- A new version is taken only after reading its source again.
