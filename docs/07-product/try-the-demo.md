# Try the demo

The demo starts the whole system on your own computer, with made-up officers and cases. It is for learning and showing. It is not an installation. **Never put real case data into it.**

## What you need
- Linux or macOS. The whole walk was tried on Linux. On macOS the start, the sign-in and the stop were tried.
- Go 1.26 or later, Node 22 and PostgreSQL 16 (on Ubuntu `apt install postgresql-16`, on macOS `brew install postgresql@16`). If the demo does not find PostgreSQL, set `PG_BIN` to the folder that holds `initdb`.
- Chrome, Edge or Firefox. Safari does not let the pages reach the signing program.
- A network connection the first time, to fetch the program libraries.

The demo makes its own database. It does not use or change any database that you already have.

## Start it
1. Open a terminal in the folder of the repository.
2. Type `make demo` and press Enter. It takes a few minutes the first time.
3. Wait for "The demo is running". The terminal then shows the addresses, and each officer's user ID, password and token PIN.

## Sign in
1. Open the demo's page, `http://127.0.0.1:18440`. It stands for the officers' desks. An installation has no such page.
2. Press **Put this token in** for the officer, for example `demo-manager`. The line above the table turns green and names the officer. Typing the PIN does not put the token in.
3. Open the main server, `https://127.0.0.1:18443`.
4. The browser warns that it does not know the certificate. Choose **Advanced**, then go on to the page. Do this once for the main server and once for the Auditor server. Do not do this for any other site.
5. Type the user ID, the password, and the code shown in the column **Code now**. Press **Sign in**.
6. A window of the signing program opens. Type the token PIN and confirm. If no window opens, use the link on the demo's page.
7. To be another officer, sign out, put that officer's token in, and sign in again.

The Auditor signs in at the Auditor server, `https://127.0.0.1:18445`, with the column **Code, Auditor server**.

A code works once. If a sign-in is refused, wait for the next code.

## What to look at
| Sign in as | Look at |
|---|---|
| `demo-io` (Investigating Officer) | The four cases. 901 is just registered, 902 is in examination, 903 is released: download its report. 904 is on hold. |
| `demo-manager` (Lab Manager) | **Alerts**: the changed text of case 904, next to the Auditor's copy. **Incoming cases**. |
| `demo-auditor` (Auditor server) | **Alerts**: the same mismatch, and the alert of the database command that made the change. |
| `demo-lead`, `demo-analyst` | The work of the laboratory on case 902. |

Case 904 was changed on purpose: the demo wrote into the database, past the system. The Auditor noticed, raised the alerts and put the case on hold.

A yellow band on every page says that this is a demo.

## Fill a page with one click
1. Open a page, for example **New case**.
2. Press **Fill with demo details** in the yellow band. It types made-up details into every empty field, makes the choices and attaches made-up files.
3. Look at the page. Then press **Next**, **Save item** or **Sign** yourself. The button signs nothing.

- What you typed yourself stays.
- For **Evidence items** it chooses a phone. For another kind, choose the kind first and then press the button.
- It does not fill **Return for changes** in a review, because that is the other way out of the page.
- A made-up new officer can be proposed and confirmed, but has no token on the demo's page and cannot sign in.

**A whole case, in this order:** `demo-io` New case · `demo-manager` Incoming cases · `demo-lead` Assign items · `demo-analyst` receive, read the image, report · `demo-lead` Technical review · `demo-manager` Final review · `demo-analyst` re-seal · `demo-io` Items to collect.

## Stop it
1. Type `make demo-stop` in the folder of the repository.
2. This stops everything and removes the demo's own folder, `/tmp/cms-demo-<your user number>`. Nothing else is removed.

After a restart of the computer, run `make demo-stop` once before `make demo`.

## If something goes wrong
- **"a demo is already here"**: run `make demo-stop`.
- **"is in use"**: another program uses one of the demo's ports (18440 to 18446, 15432, 15433, 47615). A real CMS Signing Program that is running uses 47615: close it.
- **"this computer holds an installation of the system"**: the demo does not run on a server or desk of a real installation.
- **Anything else**: the file `demo.log` in the demo's folder says what happened.
