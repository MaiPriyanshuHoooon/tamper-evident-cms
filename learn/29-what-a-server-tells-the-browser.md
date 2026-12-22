# What a server tells the browser

A browser runs whatever a page asks for unless the server limits it. The server sends these limits with each answer, as headers.

- **Content Security Policy.** It names where the page may load scripts, styles and pictures from, and which addresses it may call. Here: the server itself, and the signing program on the officer's own computer. A script slipped into a page from elsewhere does not run, and data cannot be sent elsewhere.
- **No framing.** Another site cannot show these pages inside its own page and trick the officer into clicking.
- **nosniff.** The browser does not guess that a text file is a script.
- **Strict-Transport-Security.** The browser uses only encrypted connections to this server.

The browser has a rule of its own too. A page from a server may not call a program on the officer's computer (`127.0.0.1`) unless the officer or the organisation's browser policy allows it. The server cannot grant this. The installation guide, section 12, says what to set.
