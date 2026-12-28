# Waiting that can be stopped

**Everyday picture.** You ask a shop to call back and stand beside the phone. If the shop has closed, the phone never rings. You need a way to say "I stop waiting", and the shop must hear that too, or it calls when you no longer want it.

**The technical picture.** A page asks the signing program every second whether the officer has signed. A closed window looks the same as a slow officer: the answer stays "waiting". The page cannot see the window, so only the officer can say that it is closed.

**How it works.** An `AbortController` is a switch. Its `signal` goes to everything that waits. `abort()` ends all of it at once. `AbortSignal.any([a, b])` makes one signal from two switches: here "the officer left the page" and "the officer pressed Stop". After the stop the page also tells the program to forget the request, so that a late PIN signs nothing.

**Where.** `web/src/signer.ts` (`until`, `stopByOfficer`).
