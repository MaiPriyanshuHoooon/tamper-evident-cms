# User Guide

<!-- Maintainers: describe only what is shipped. A section stays "Planned" until its feature is built and approved; then replace the note with the real steps in the same commit. Items marked P2 or P3 are in later phases (see ../05-delivery/build-phases.md). -->

To try the system on your own computer with made-up data, see [Try the demo](try-the-demo.md).

## 1.0 Your first password and authenticator device
You can do this once your user record has been proposed and confirmed by two people.
1. Do it alone. Nobody else should see the screen.
2. Put your DSC token in the computer and start the CMS Signing Program.
3. Open the system. On the sign-in page, select **First sign-in? Set your password and authenticator**.
4. Type your user ID, and a new password of at least 12 characters. Type the password again. A sentence that you can remember is a good password.
5. Select **Continue with your DSC**. Type your PIN in the signing program's window. The web page never asks for it.
6. The page shows a key once, as a QR code and as text. Add a new account on your authenticator device and scan the code. If the device cannot scan, type the text by hand (time-based code, 6 digits, 30 seconds). Do not photograph the code or the text.
7. Type the code that the device shows and select **Confirm**. Your password and device are saved only now.
8. Wait for the next code, then sign in. The code you typed here cannot be used again.

- You have 10 minutes. After five wrong codes, select **Start again**. A new start shows a new key; remove the old entry from your device.
- If you load the page again or leave it, the key is gone. Start again.
- If set-up is refused, the message does not say why. Check your user ID, your token, and that you have not set a password before. After 5 tries in 15 minutes you are asked to wait.
- If you forget the password, or lose the device, you set that one anew yourself (section 1.0a). If you lose both, two officers reset them.
- The Auditor does this once more on the Auditor server's own pages, with another password. That makes a second entry on the device.

## 1.0a Forgotten password or lost authenticator device
On the sign-in page select **Forgot password or lost phone?**. You need not be signed in.

| What happened | What you need | Who acts |
|---|---|---|
| You forgot the password | Your DSC token and your authenticator device | You alone |
| You lost the authenticator device | Your DSC token and your password | You alone |
| You lost both | Your DSC token, after the reset | Two other officers, then you |

### You forgot the password
1. Put your DSC token in the computer and start the CMS Signing Program.
2. Select **I forgot my password**. Enter your user ID, the new password twice and the code that your device shows.
3. Select **Continue with your DSC**. Type your PIN in the signing program's window, then select **Sign** there.
4. It is saved at once. Sign in with the new password and the next code.

### You lost the authenticator device
1. Put your DSC token in the computer and start the CMS Signing Program.
2. Select **I lost my phone (authenticator)**. Enter your user ID and your present password.
3. Select **Continue with your DSC**. Type your PIN in the signing program's window, then select **Sign** there.
4. Scan the new code with your new device, or type the key. Type the code that the device shows and select **Confirm**. You have 10 minutes.

- The new password must differ from the old one.
- All your open sign-ins end.
- A refusal does not say which detail was wrong. After 5 tries in 15 minutes you are asked to wait.
- At your next sign-in your pages say what was changed and when. If you did not do it, tell the Auditor and ask for a reset by two officers.
- **Whoever has your DSC token, its PIN and your authenticator device can set a new password.** Keep them apart. Report a lost token or device at once.
- A change made on the main system is recorded in the ledger. You cannot make it while a reset by two officers is under way, while your account is deactivated, or while the whole ledger is on hold.
- An Auditor has a second account on the Auditor server. Change it there, on its own pages. That also works while the ledger is on hold.

### You lost both: reset by two officers
Tell your Super Admin. A Super Admin tells the Lab Manager.

| Whose sign-in | Who proposes | Who confirms |
|---|---|---|
| Any officer, also the Auditor | Super Admin | Lab Manager |
| The Lab Manager | Super Admin | Auditor |
| A Super Admin | Lab Manager | Auditor |

**The one who proposes**
1. Super Admin: open **Users**, part **Reset a sign-in**. Lab Manager (for a Super Admin): open **User changes** and type the Super Admin's user ID.
2. Choose the user, and **Password**, **Authenticator device** or **Both**. Enter the reason. It stays in the ledger: never write a password in it.
3. Select **Sign**. Nothing changes yet.

**The one who confirms**
1. Open **User changes**, or the list **Waiting for your signature**, and open the item "Reset of sign-in".
2. Make sure that the officer really asked for it.
3. Select **Confirm and sign**. The old password or device stops working at once, and the officer is signed out everywhere.

**The officer**, alone, within 24 hours, with the own DSC token:
1. On the sign-in page select **First sign-in? Set your password and authenticator**.
2. Under **What do you set?** choose what was reset.
3. Only the password: enter the new password twice and the code that your device shows. It is saved at once.
4. Only the device: enter your present password, then add the new key to the device as in section 1.0.
5. Both: do all the steps of section 1.0.

- After 24 hours a new reset is needed.
- At your next sign-in your pages say what was reset, when, who proposed it and who confirmed it. If you did not ask for it, tell the Auditor.
- **A lost DSC token is another matter:** the certificate is replaced by a user change. If the password is lost too, both changes are needed. Then set up with the new token.
- An Auditor sets the new one twice: on the main system and on the Auditor server's pages.
- A deactivated account cannot be reset. While the whole ledger is on hold, nothing can be reset.
- **Nobody can reset when two of these are locked out at the same time:** the only Super Admin, the only Lab Manager, the only Auditor. The system then has no way back. Give a second person an account for one of these roles to prevent it.

## 1. Signing in
Forgotten password or lost phone: select **Forgot password or lost phone?** on the sign-in page (section 1.0a).

*Sign-in works on an installed server (F5.5). Set your password and authenticator device once, before your first sign-in (section 1.0).*
1. Insert your DSC token and start the CMS Signing Program. On a Windows computer set up with the set-up program, it starts by itself when you sign in to Windows: keep its window open. If you closed it, sign out of Windows and in again.
2. Enter your user ID and password, then the one-time code shown by your authenticator device. Select **Sign in**.
3. The signing program opens its own window and asks for your DSC PIN. You type it there once for the whole sitting. The web page never asks for it. You can put the token in after the program has started. The window shows what the PIN is asked for (sign-in or set-up) and the address of the server. Check that it is the address of the page you are using. A signing program of an older version is refused with a message: ask your administrator to install the current one.
4. The page shows "Waiting for your DSC…", then "Checking…". To stop, select **Cancel and start again**. The program's window then asks for nothing more. The same happens when you leave the screen, close the page or load it again: a PIN typed in the old window is not used.
5. If sign-in is refused, check your details and try again. The message is the same whichever detail was wrong. After too many tries you are asked to wait.

If your sign-in ends while you are working, the sign-in screen appears and says so. What was typed in **New case** and not saved is lost. A saved draft is opened again from **My cases** (2.1).

**Leaving a page with typed text.** The page asks before you lose text that is not saved: at a menu entry, the back button, **Sign out**, and when you load the page again or close it. Select **Cancel** to stay. It cannot ask when the sign-in ends by itself, or when the token is removed: the text is then lost.

**Two officers on one computer.** When you sign out, every other tab of the browser is loaded anew at once and shows the sign-in screen. A tab that finds that another officer, or another role, is now signed in is loaded anew too. Neither asks a question. What was typed in such a tab and not saved is gone, and nothing of it is sent.

Every sign-in, including a failed one, is recorded. After 30 minutes without use of the signing program your token locks. Use means a click in its window, or a request to sign or to pick a file. Work in the web pages alone does not count. You stay signed in; the signing program asks for your PIN again at your next signature. Signing out ends the sign-in and locks your token, also after you loaded the page again or from a second tab. So does removing the token: within a few seconds the page says so and shows the sign-in screen. This needs the signing program to be running and the page to be open. Take your token when you leave your desk.

**If the token cannot be read** (a fault of its driver, or a second token plugged in), the program locks your token and nothing can be signed. If it lasts, the sign-in ends and the page says that the token could not be read. Check that only one token is inserted, then sign in again.

**If your account was changed** (role, active or certificate) since your last sign-in, your pages say when, what the role is now, who proposed the change and who confirmed it, and the number of the ledger block. Each change since then is said on its own. A change of your certificate, role or account ends your sign-ins at once, so sign in again. If your certificate was replaced, it says so and gives the SHA-256 fingerprint of the new one. If you did not expect it, tell the Auditor.

**If sign-in is refused**
- The message is the same whatever was wrong. Check your user ID, password, code and token, and try again.
- After 5 wrong tries in 15 minutes you are asked to wait. The wait is at most 15 minutes.
- Wrong tries made by someone without your DSC token do not stop you from signing in with it.
- Your DSC must not be cancelled, and the server must hold the current list of cancelled DSCs of its authority. If every officer of one authority is refused, tell your administrator.
- If the page says the signing program does not answer although it is running, ask your administrator to check the browser setting.
- One sign-in request works for 10 minutes. If you left the page open longer, start again.
- A sign-in ends 12 hours after it began, or after 2 hours without use of the system.

## 1a. How you sign
*The signing program is built and joined to the web pages.*
1. The signing program opens its own window and shows you every field that is about to be signed, and each file you picked with its fingerprint.
2. Check it, then select **Sign**. You are not asked for the PIN again. Each field has a plain name, with the name stored in the record beside it.
3. If the token was locked, you are asked for the PIN again.
   - While the signing program has not answered, the web page is locked: nothing can be typed and it cannot be left. A line at the foot of the page says so. To stop, select **Cancel** in the signing program's window.
   - The page does not start a second signing in another tab of the same browser meanwhile.
4. To add a file, pick it in the signing program's window, not in the web page. If the file changes after you picked it, nothing is signed. Pick it again.
   - **A large file takes long to read**, about an hour for a large disk. The web page and the window show how much is read. Keep the signing program running and the page open. **Cancel reading** stops at once.
   - A file that was read quickly is read again when you select **Sign**. A file that took longer than about 2 minutes is not read twice. The window says when it was read and that it was not read again. The program checks that it is the same file, with the same size and time of change. Do not move, rename or open it for writing before you sign.
   - Your token may lock during a long reading. You then type your PIN again when you sign.
   - A reading of more than 2 hours ends your sign-in. Sign in again and pick the file again.
5. A mark such as `\u202e` in the text is a hidden character. Check who wrote the text before you sign.
6. To take a file off the page before you sign, select **Remove** beside it.
7. After you sign, the program asks the Auditor server itself for its receipt of the record. Until it has the receipt, the window says "Signed, awaiting Auditor". Then it says "Auditor's receipt received", with the ledger block number.
   - The web page says "Signed, awaiting Auditor" too: after you sign, and in the custody history and printed receipts beside a step that has no receipt yet.

**If the program warns you about a receipt**
- The window opens by itself when no receipt has arrived 5 minutes after you signed. It opens at once if the Auditor holds something other than what you signed, or if its answer cannot be trusted.
- If the page told you that nothing was saved, there is no record and no receipt. Select **I have read this**.
- If the page said it was saved, tell the Auditor. Give the case, the action and the time shown.
- Only the officer who signed can put a warning aside. On a shared computer, others see only that a record of another officer waits. That officer must sign in there to see it.
- A record that needs two officers is saved only when both have signed. The first officer is warned if the second has not signed within 5 minutes. Check that the second signature was made.
- The program can ask only while your token is unlocked. If you signed out or closed the program first, it asks again when you sign in with the same token.
- The program keeps the list of records without a receipt in its reports folder. Do not delete or change that file.

Type your PIN only in the window with the title "CMS Signing Program". Never type it in a web page of the system.

If a message says that your certificate does not lead to an installed root, your token lacks the certificate of the authority that issued your DSC. Ask the administrator or the supplier of the token to add it.

When one click covers several cases, all of them are saved or none. If you cancel or the signing program refuses, nothing is saved. If the message says it is not known whether the step was saved, open the custody history before you sign again.

Only custody and decision steps are signed. Only the report download and comments are recorded as session actions, marked "session"; they change no record.

### Records that more than one officer signs
These are a change of Investigating Officer, a change of analyst after receipt, and a correction of what identifies a device.

| Record | First signer and where | Then |
|---|---|---|
| Change of Investigating Officer | Lab Manager: **Dashboard** → **Items** of the case → **Change the Investigating Officer** | The new Investigating Officer |
| Change of analyst after receipt | Team Lead: **Team** → **Change analyst** | The present analyst, then the new one |
| Correction of what identifies a device | Investigating Officer: **My cases** → **Correct a record** | The Lab Manager named on the page |

1. The first officer starts the action and signs it. Nothing is saved yet. The message names the officer who signs next and the time it must be signed by.
2. **Tell that officer at once.** All signatures must be given within 10 minutes of the start. The system sends no message.
3. The next officer signs in on his or her own computer. The dashboard shows "Waiting for your signature". The list is read again every 20 seconds while you are using the page; after 5 minutes without use it waits until you move the pointer or type. Select **Open**.
4. Read every field. It is the same as in the signing program's window. Select **Sign**, or **Refuse**.
5. When the last officer signs, the record is saved and the block number is shown.

- **Refuse:** the page asks you to confirm. Nothing is saved. The first officer must start again if the action is still needed.
- **Withdraw:** the first officer can withdraw it from "Started by you" before the last signature.
- **Out of time:** after 10 minutes the action is removed. Start it again.
- Being asked to sign does not let you open the case.

### New list of cancelled certificates (Super Admin and Lab Manager)
The certifying authority publishes a list of the DSCs it has cancelled. The system has no outside network, so the list is brought on removable media. Two officers put it into use.

**When.** If the newest list is more than 7 days old, a warning stands at the top of every page of the Super Admin, the Lab Manager and the Auditor. Bring the new list well before the date "next list due". After that date nobody can sign in or sign with a DSC of that authority.

**The root's list.** The root authority has a list too, of the issuing authorities it has cancelled. Bring it in the same way, or put it into the folder. Without it the system does not notice that an issuing authority was cancelled, and the server log warns of this.

**What you need.** The list (a `.crl` file) and the certificate of the authority that signed it. If there are authorities between it and the root, one file holding all of them, the signing one first.

1. **Super Admin:** open **Cancelled certificates**. Choose the two files. Select **Sign**. Read what the signing program shows and sign. Nothing is in use yet.
2. **Tell a Lab Manager at once.** The second signature must be given within 10 minutes. The system sends no message. Only a Lab Manager can give it.
3. **Lab Manager:** open **Cancelled certificates**. Under "Confirm a new list", check the authority, the number and the dates. Some lists have no number; the page says so. Select **Sign**.
4. The message gives the block number. The list is in use at once. Officers it cancels can no longer sign in or sign.

**The list is refused** if it cannot be read, if it is not signed by the authority whose certificate you gave, if the system does not trust that authority, if it is past its "next list due" date or dated in the future, or if it is not newer than the list the system has. Some authorities give two lists: one for user certificates and one for authority certificates. Both are taken, one at a time, and the page says which kind each one is. Each counts for its own kind only, so bring the newest of both. A list is refused if it covers only some certificates in any other way (only some reasons, only the changes), or may be only one part of its list. Then get the full list of the authority. It is also refused from an officer whose own certificate it cancels: another officer of the same role must sign.

**Then, the Auditor server.** It does not take the list from this step. Ask its administrator to put the same file into the Auditor server's folder. Best before the Lab Manager signs.

**If nobody can sign in** because the list has run out, the server person copies the list into the folder on the server (installation guide, section 9). This way is for installation and for this case. **It is not recorded in the ledger.** Write it in the paper record of the site.

## 1b. Reading the screens
The screens show the records of the system. The dashboards list every case you may see. The results of **Find cases** come in pages.

**Help.** Select **Help** at the foot of the menu. It shows the steps of your role. Under a step stands a picture of the page, with an arrow at the place that the step names. Select a picture to enlarge it; the arrows beside it, or the arrow keys, show the picture before and after. The list at the right takes you to a topic.

**The bell.** The bell at the top shows what is new for you: alerts, records that wait for your signature, reminders and changes of your own account. The red number counts open alerts. The blue number counts the rest.

**The search box at the top.** Select it, or press **/**. Type a part of a case number, an FIR number, a station, an item or an officer's name. **Find cases** opens and shows the cases while you type. Under them stand the pages and the Help steps that hold your words. If you have typed something on a page that is not saved, press Enter to go to the results; you are asked first.

**Search everything.** Press **Ctrl K**, or **⌘ K** on a Mac. Type a word. You see where it stands on the page that is open, then pages, cases, the words on other pages, and Help. Choose with the arrow keys and press Enter: you are taken to the place and the word is marked. You find only what your role may open.

**Back and forward.** On a page that was opened from another one, the arrow beside the heading takes you back. After that, an arrow to the right takes you forward again.

**Sign out.** The entry above Settings in the menu. While you sign, it stands in the bar at the foot of the page.

**Settings.** At the bottom of the menu.
- Your account, to read. Two other officers change it.
- A new password or authenticator device, with your DSC token. You then sign in again.
- Theme: light, dark, or as this computer. Less motion. These stay in this browser.
- The keys that you can use.

**Filter a list by a column.** Each column of a table has a small funnel beside its name. Select it and a small panel opens:
- a column of dates or times: from and to; for a time you may also enter the hour;
- a column of numbers: from and to;
- any other column: a word that it contains. Where the same few words come back, such as a status, you can also tick them.

Select **Done**, or click beside the panel. A blue funnel means that the column is filtered. Filters of several columns work together. The line above the table says how many rows are shown and whether a row with a problem is hidden. **Clear all filters** brings every row back. A list with several pages filters only the page that is open, and says so. A printed table also says how many rows are shown.

**A signing window that you closed.** Select **Window closed? Stop waiting** at the foot of the page. Nothing is signed, and the button can be used again.

**Light or dark.** Select the moon or the sun in the top bar, or on the sign-in page. The choice stays in this browser. Printed pages are always light.

**Password.** While you type a password, the eye beside it shows the letters. They are hidden again when you leave the field.

**A case that is stopped.** If a stored record of a case differs from the ledger, its pages say "This case is stopped" and show nothing of the case. Tell the Lab Manager.

**Menu and status.** The menu on the left depends on your role. A page that is not built says so. Status is an icon and words (section 8). Red marks only refused, mismatch, on hold and alerts.

**Dashboard.** Your first page after sign-in.
- The boxes at the top are counts.
- A row with a red line at its left edge is on hold.
- A case returned to you is shown as "Returned to the unit". It is always listed, also in a long table.
- Select a case number to open its custody history.
- A dash (—) means nothing is recorded.
- A released report is collected under **Reports ready**, through the signing program (2.4). The Auditor server answers one officer at most 60 times an hour for this.

**Find cases.** Select **Find cases** in the menu. It is for the Investigating Officer, the Lab Manager, the Team Lead and the Analyst.
- Type any part of a case number, FIR number, police station, item mark, make, model, serial number, IMEI or officer's name. Capital and small letters are the same. With several words, all of them must be found.
- Narrow the list with **Status**, **On hold only** or **Overdue only**, then select **Search**. With nothing typed, all your cases are listed.
- **Overdue** means that the legal due date has passed and no report has been released.
- You see only the cases that you may open. The number of cases counts only those.
- Device lock PINs, comments and report text are not searched.
- 50 cases are on a page. Use **Previous** and **Next**.

**Lists on a page of their own.** The same lists as on the dashboard, without the rest.
- Lab Manager: **Priority queue** and **Analysts' open items** in the menu. An acting Lab Manager has **Priority queue**.
- Investigating Officer: **Items to collect** in the menu.
- Every list of cases shows the **Legal due date**, where one was entered. "Overdue" is written under a date that has passed while no report is released.

**Reminders.** A part of the bell. It shows only what you can act on, and it is not there when there is nothing to tell. Nothing is sent by e-mail or message.
- **A case that is overdue, or due within 7 days.** It is shown to the officer whose step is next. "Overdue" means that the legal due date is before today (IST) and no report is released. A case that was sent back is shown to its Investigating Officer. A case on hold, or reopened for an amended report, is not listed.
- **A broken seal** that waits for the Lab Manager.
- **Your DSC certificate**, from 30 days before it ends. The Super Admin sees the names and dates of all users, and no case data. A certificate with which its officer has not signed in yet is not known to the server, so it is not listed.
- The Auditor sees them on the main system. The Auditor server has alerts only.

**Waiting for your signature**, also in the bell, lists besides the records of others, for the Lab Manager, a release of a hold that the Auditor has signed and a new list of cancelled certificates.

**Custody history.** Enter the case reference and select **Open**.
- **Custody timeline:** a table of the steps, each with its number among the case's records, time (IST), action and officer, "DSC signed" or "(session)", ledger block, and whether the Auditor has received it.
- A long timeline shows its first 50 steps and every step still awaiting the Auditor. The number of steps is written above it. Select **Show all** to see the whole.
- **Ledger check:** whether records are missing and whether each check matched. "Not checked yet" does not mean it matched.
- "Checked against the ledger on opening" is shown only when every check matched.
- If the page says "This case did not pass every check", do not rely on it. Tell the Auditor.
- "Some checks have not run yet" means that nothing differed so far. You see it when the Auditor server cannot be reached, so the case could not be compared with its copy, and while a record still waits for the Auditor.
- If the system says the case "did not pass its check, so nothing is shown or released", tell the Lab Manager. Do not try another way. The refusal is recorded and the Auditor server is told.
- **When a check stops a release or a download.** The system checks the case, asks the Auditor server and reads every file of the case again. A large file takes a few seconds for each gigabyte. If a check stops it, nothing is saved, and the message says why:
  - "did not pass its check": a record or a file is not as it was recorded, or a file is missing. Tell the Lab Manager.
  - "The Auditor server cannot be reached": try again later. Tell your administrator if it continues.
  - "A record of this case has not reached the Auditor server yet": wait a few minutes and try again. After 5 minutes of waiting an alert is recorded.
  - "The case is on hold": no action can be taken on it. No step is saved, nothing is released and no lock PIN is shown. Tell the Lab Manager. A change of the records outside the system was found, in this case or in the whole ledger. Work starts again after the Auditor and the Lab Manager have released the hold. After a restore of the main server it can start again before they sign (section "After a restore of the main server").
  - "A record was added while the case was being checked": open the page again and repeat.
- A receipt of an uploaded evidence file is also stopped if the stored file has changed. Record the difference instead.
- **When a signed step is refused because a record was changed.** Before any step is saved, the system compares what it holds about the case, and about the officers the step names, with the ledger. If something was changed outside the system, the step is not saved. The message says the case "did not pass its check"; it is the same message as on opening a case. Do not sign again and do not try another way. Tell the Lab Manager. The refusal is recorded, the Auditor server is told, and the changed record is left as it is.
- A corrected record shows the old value, the new value and the reason.
- **Remaining steps** and **Files and fingerprints** are below. The download of the report stays listed until the latest release was downloaded, also after re-sealing and after an amended release of a closed case. Point at a shortened fingerprint to see it in full.

**Printed receipt.** After the Lab Manager has accepted a case, and after items were returned to the officer, its custody history has the button **Printed receipts**. Anyone who may open the case may print them.
- Choose the hand-over at the top: **Handed in** or **Returned**. Then select **Print this receipt**.
- The paper shows the case, each item with its seal number, condition and recorded fingerprint, who handed over and who received, the time in IST, the ledger block with its code, and a QR code.
- The QR code holds only the case number, the block number and the block code. It holds no name and no lock code, and leads nowhere.
- The paper is not signed. To check one, open the same receipt in the system and compare the block code and the words. The ledger is the record.
- A fingerprint of a device image is taken after the hand-in, so it is on the return receipt only.

**Long tables.** A long table shows its first 50 rows, and every row on hold or with a problem. Select **Show more** for the next rows, or **Show all**. The browser's "find on page" searches only the rows shown.

**Less movement on the screen.** Turn it down in your computer's settings. The exact words differ between versions.
- Windows 11: Settings → Accessibility → Visual effects → turn off **Animation effects**.
- Windows 10: Settings → Ease of Access → Display → turn off **Show animations in Windows**.
- macOS: System Settings → Accessibility → turn on **Reduce motion**.

The pages then appear at once, without animation.

### Acting officers (an officer is away)
A Team Lead can act for the Lab Manager. An Analyst can act for a Team Lead. It is for fixed days and ends by itself.

**To appoint**
1. **Super Admin:** open **Acting officers**. Choose the officer who is away, the acting officer, the first day and the last day. The first day is today or later. Select **Sign**.
2. **Lab Manager** (when a Team Lead is away) or **Auditor** (when the Lab Manager is away): open the proposal in the bell at the top. Check both officers and the days. Select **Confirm and sign**.

Until then the page **Acting officers** shows the proposal under **Waiting for confirmation**, also a proposed early end. A proposal cannot be taken back. It gives no rights while it waits.

**An absence that starts today** (for example sudden sick leave): choose today as the first day. The acting officer gets the rights when the second officer confirms, not earlier. Nothing signed before that becomes valid.

**To end it early:** the Super Admin selects **End early** beside the appointment. The same second officer confirms it. It ends at that moment.

**As the acting officer**
- From the first day, and not before the confirmation, a line at the top of every page says for whom you act and until when. The menu has a part **Acting as …**.
- You do the case work of that role and sign with your own DSC. The record shows "acting for". The audit log names the role when you open a case.
- You do not change users, handle cancelled certificates, alerts or holds, or make court packages.
- You cannot review your own report, or name yourself as analyst or second signer of work you do for another.
- After the last day the extra pages are gone and the server refuses the actions.
- What you signed stays in the record. If you signed a record with a mistake, correct it before the appointment ends.
- After the appointment ends you cannot. For an acceptance that you signed as acting Lab Manager, the Lab Manager then corrects it (section 3).

The officer who is away keeps all rights and can still act.

## 2. Investigating Officer
Forgotten password or lost phone: select **Forgot password or lost phone?** on the sign-in page (section 1.0a).

### 2.1 Register a case
1. **New case** → fill in the case details: reference, unit, nature of offence, examination required, requested priority and reason. The case number looks like 311/2026: no leading zero, and a year from 2000 to this year. Every text needs at least one letter or digit. A text with a hidden character, which nobody can see or which changes the reading order, is refused; type it again instead of pasting it.
2. Fill in the legal details: FIR, General Diary or court-order number and date (at least one), police station, sections of law, forwarding court, and whether the matter was pending before 1 July 2024.
3. Enter the legal due date and its reason (for example, accused in custody). The system does not work this date out.
4. Attach the request letter, seizure list and seal impression. You pick each file in the window of the signing program. Only PDF, JPEG, PNG and raw image files are taken.
5. **Next: evidence items**. A red star marks each field that you must fill in. If one is empty, or holds something that cannot be signed (only "-", for example), a message with the right format appears at the field and the next step does not open. A wrong value has its message as soon as you leave the field. A case number that is already used is refused here too. **Save draft** also takes an incomplete case, with the item you are still typing.
   - If the server does not accept a value, the message names the field and the item, for example `Check "IMEI" of item A`. Nothing was saved. Correct the field and sign again.

**A large file and a lost connection.** A file larger than 8 MB is sent in parts. The page shows how much has been sent.
- If the connection breaks, the page says that it waits, and goes on by itself. Leave the page open.
- If the page was loaded again, or you had to sign in again, open the same page of the same case or draft, and pick the same file again. It goes on from where it stopped. For a new case, open **New case** again, or its draft.
- **Stop sending** stops it and removes the half-sent file from the server. Picking the same file again sends it from the start.
- A half-sent file is removed after one day without a new part, and after one hour if none of it has arrived. You can have five half-sent files at one time, of at most 40 GiB together.
- If a case is put on hold while a file is being sent, the page says so and stops.
- Another officer cannot go on with your half-sent file, and nobody can open it.

**Open a saved draft again:** **My cases** → **Saved drafts** → **Open draft**.
- What you typed is there. A device lock that was saved shows "Held, hidden".
- Attach every document and photograph again, or select **Leave out**. The signing program signs only files you pick in this sitting.
- **Next: review and sign** can be signed only when nothing is missing.

**Delete a saved draft:** **My cases** → **Saved drafts** → **Delete**, then confirm. What was typed and any device lock PIN or pattern held with the draft are removed and cannot be brought back. Nothing is added to the case record; the activity log keeps the request. You can keep at most 200 drafts.

**Two drafts of one case.** Signing uses only the draft that is open, with its device lock PINs. Another draft of the same case is not used and is kept; the page says so after signing.
- The message "The device lock PIN or pattern of item … is not held any more" means that the draft was changed or removed in another tab or window. Nothing was saved. Open the item, type the PIN or pattern again, **Save item** and sign again.

### 2.2 Add evidence items
1. Choose the item type and fill in the seal number, seizure details and device details (make, model, colour, serial number and the identifiers that apply). The mark is given by the page. A seal number may have only letters, digits and `- / . _`, with no spaces. A serial number, UIN, UID, Cloud ID or ICCID may have only plain letters, digits and signs. One case holds at most 500 items.
2. Record the condition: power on or off, network isolation, battery level, visible damage, SIM and memory card. Attach at least one photograph.
3. For a device lock, enter the PIN, password or pattern. A pattern is drawn on a 3 × 3 grid. It is stored encrypted. Afterwards everyone sees "Held, hidden".
4. If you upload files from another source, such as bank CCTV clips, attach that source's signed Part A.
5. **Save item**. If something is missing, a message appears at the field. Repeat for each item.
   - If you choose another type, or open another item, while this one is not saved, the page asks first. If you say yes, what was typed and the files attached to that item are dropped.
6. **Next: review and sign** → check what is listed. It shows every field in words, the documents, and each item with its photographs → **Sign**. The signing program shows the same content; select **Sign** there too. One signature covers the case and all items shown. After it, the case cannot be changed on this page and no draft is kept.
- If the program asks for your PIN again, the page was reloaded or your token locked. Type it in the program's window.

### 2.3 Correct a rejected case
1. **My cases** → **Correct and send again**. Read the reason at the top of the page.
2. Correct the case, the documents and the items. You send the whole registration again, not only the changes. Attach each file again, or select **Leave out**.
3. For each item with a device lock, type the PIN, password or pattern again. The earlier one is never shown.
4. **Next: review and sign** → **Sign**. The case goes back to the Lab Manager. The earlier versions stay in the record.

Only the officer who holds the case can send it again. An item you leave out is shown as "removed".
- To take an item out, select **Remove** in its row and confirm. The files attached to it and its lock PIN go with it. A new item may get the same mark: it starts empty, so type its PIN again if it has one. The same **Remove** is there while you register a new case. Do not give an item a mark that differs from an earlier mark only in capital letters.

### 2.4 Receive the report and the items
*Built: the report download, the court package and signing for returned items.*
1. Open the **Dashboard**. Under **Reports ready**, select **Download** on the released case.
   - The signing program's window asks you to check with the Auditor. Select **Check with the Auditor**.
   - The program asks the Auditor server what was released. It does not believe the web page or the main server about this.
   - The reports are saved in the reports folder of your computer only when every one matches the released one. The name of each file holds the case, the item and the start of its fingerprint. An earlier file is never written over.
   - The download is recorded as a session action with the fingerprints. You sign nothing.
   - An item released as "Not examined" has no report file.
2. Nothing is saved when the case is on hold, the Auditor server cannot be reached, its answer cannot be trusted, or a report differs from the released one. The screen says which.
   - If a report differs, the signing program tells the Auditor. Do not use the report. Tell the Auditor yourself too.
   - If the window says the Auditor was **not** told, tell the Auditor yourself.
3. If the screen says the report is saved but not recorded, select **Download** again.
4. **Court packages** → type the case reference → **Open** → **Export draft**. Your browser saves one ZIP file. **Open the certificate to print it** shows the certificate on its own. Both work as described under **Court package** in section 3.
5. When the laboratory returns items, check each new seal and sign for them. Enter the seal number of each item and who handed it over. Only the officer who holds the case can sign: the one who registered it, or the new IO after a change of IO. If a seal number differs from the one recorded at re-seal, the system refuses the return; do not accept the item and tell the Lab Manager.
- You can sign for returned items only when every item of the case is re-sealed or kept. Until then the server refuses with "The case is not in a state for this action."
6. The case closes when every item is returned, or kept by the laboratory with a signed reason. An item marked "Not examined" is also returned or kept.
- Uploaded files are not returned. The release records them as kept. A case with uploaded files only is closed by the release; the report can still be downloaded.

### 2.5 Correct a mistake after acceptance
**My cases** → **Correct a record**. Choose what to correct, read the old value, type the new value and the reason, and sign.

You can correct a mistake from the acceptance of the case until its release. The first record is never changed. A new signed record names it, gives the new value and states your reason.

| You signed | You can correct | Who signs |
|---|---|---|
| The registration (IO) | Offence, examination asked, priority reason, due-date reason, colour, place of seizure, damage | You |
| The registration (IO) | Make, model, serial number, IMEI, UIN, UID, MAC address, Cloud ID, "pending before 1 July 2024" | You, then a Lab Manager |
| The registration (IO) | FIR, General Diary and court-order number and date, sections of law, forwarding court, police station | You, then a Lab Manager |
| The acceptance (Lab Manager) | Notes of the checks, damage seen on arrival | You |

- An FIR number that was never recorded cannot be added by a correction: a correction only replaces a value.
- Nothing else can be corrected. This includes the case reference, the unit, the IO, the registration day, other dates, names, seal numbers, item marks, photographs, fingerprints, priority, decisions and assignments.
- The old and the new value stay visible: on the case's timeline, on the review pages, and in the court package.
- **After the technical review:** if you correct what identifies a device, or the examination asked, the case goes back to the Team Lead. It cannot be released until the Team Lead has approved the reports again, or returned them. Other corrections change nothing.
- You can only replace a value. You cannot add a value that was left empty, or remove one.
- The new value follows the same rules as at first entry, for example the check digit of an IMEI.
- To correct a correction, correct the first record again.
- Only the officer who signed the record can correct it. After a change of IO, the registration can no longer be corrected.
- One exception: an acceptance that an acting officer signed. When that appointment has ended, the Lab Manager can also correct it (section 3).
- Before acceptance, a rejected case is corrected by sending it again (2.3). After release, nothing is corrected.
- A case on hold cannot be corrected.

- **A record that cannot be read:** if a step is refused because an earlier record of the case cannot be read, the message names its number. Do not try another way; report it to the Auditor.

## 3. Lab Manager
Forgotten password or lost phone: select **Forgot password or lost phone?** on the sign-in page (section 1.0a).

*The dashboard, acceptance and rejection, the final review, decisions on single items, the change of Investigating Officer, the custody history, the court package and the confirmation of a user change are built.*

- **Accept or reject:** **Incoming cases** → **Accept or reject**.
  1. Read the registration as the Investigating Officer signed it.
  2. Answer whether the seals are intact, the documents all present and the items as described. Write notes if needed, and who handed the items over.
  3. For every item, record the condition on arrival, with at least one photograph.
  4. Choose the priority. The one the Investigating Officer asked for is shown beside it.
  5. Select **Sign**. To reject instead, give the reason under **Reject instead** and sign.
  - A failed check (for example a broken seal) is recorded in the acceptance; it does not stop you accepting.
  - You cannot accept, reject or release a case that you registered or held as IO.
- **Final review:** **Final review** → **Review**. Each item is listed with the fingerprint of its report.
  - **Uploaded files:** the page says which items are uploaded files. Your signature of the release also records them as kept.
  - **Release the report:** select **Sign**. The server releases only when the Auditor server can be reached and has every record of the case. Otherwise it says why, and nothing is saved.
  - **Return for changes:** tick the items, give a reason for each, and sign.
  - You cannot do the final review if you did the technical review.
  - You cannot do it either if you were ever the analyst of an item of the case (you signed its receipt, or were named its analyst after the case was reopened). The page says so and offers no signature. Another Lab Manager, or an officer acting as Lab Manager, does the review.
  - A case can leave your list and go back to the technical review: the record of a device, or the examination asked, was corrected. The case's timeline shows the old and the new value. It returns to you after the Team Lead has approved again.
  - Under **Files**, select **Report** or **Log** to get a copy of the file of an item. The system checks it against its fingerprint before it gives it to you. The files cannot be opened while the case is on hold.
- **Court package:** **Court packages** → type the case reference → **Open**. The case's Investigating Officer has the same page.
  - The package is made after the reports are released, and never while the case is on hold.
  - **Export draft** checks the case again and reads every released report again. Then your browser saves one ZIP file. If a check fails, nothing is saved and the page says why.
  - "The Auditor server has not yet checked the newest record of this case": the system has asked it to check now. Wait a few minutes and select **Export draft** again.
  - The certificate is in the ZIP file as `certificate.txt`. **Open the certificate to print it** shows the same text.
  - If the case was reopened, the certificate says when and for which items, and marks each report version **current** or **replaced**. While the amended report is not released, it says so.
  - The certificate is a draft. Each person who signs fills in every line marked "To be filled in by the person signing", ticks the boxes that are true, and signs on paper.
  - The statements are in the words of the Act: the Schedule of the Bharatiya Sakshya Adhiniyam, 2023 (Part A and Part B), or section 65B of the Indian Evidence Act for an older matter. Read each one. Strike out what is not true. No law officer has looked at the draft yet.
  - Lines under "Added by this system. Not part of the form." are notes: who is to sign, and where each hash value comes from.
  - The check program `cms-verify` is not inside the ZIP file. The court or the defence gets it separately (section 8).
  - Every export and every certificate is recorded in the audit log.
- **Items of a case:** **Dashboard** → **Items**.
  - **Not examined:** offered for an item with a recorded mismatch. Give the reason and sign.
  - **Broken seal:** an item shown as **Seal broken, waiting** needs your decision. Read the analyst's note, and open the photographs from the case timeline. Give the reason, then sign either **Let the work go on** or **Send the item back**. You cannot decide on a seal that you recorded yourself.
  - **Keep an item:** offered after release. Give the reason and sign. This applies to items marked "Not examined" too. An uploaded file needs no such step: the release records it as kept. Only for a case released before this rule is it kept here.
- **Corrections:** you can correct your notes and the damage recorded at acceptance, until release (2.5), on the **Items** page. The same holds for an acceptance that an acting Lab Manager signed, when that appointment has ended (last day passed, or ended early). You sign with your own DSC and give the reason. The old value stays in the history. You cannot do this for a case that you registered or held as IO. When an IO corrects what identifies a device, a Lab Manager signs after the IO.
- **Change of IO:** on the **Items** page, choose the new officer and give the reason. You sign first, then the new officer. From then on only the new officer can sign for the case. It is not allowed on a closed case.
- **Integrity alert:** the dashboard shows it at the top, and **Alerts** in the menu carries the number of open incidents. The case is on hold already, without any step by you. It is released only when the Auditor and you have both signed.
  - **Alerts** shows each hold with the record that differs, the value in the Auditor's copy and the value on the main server, and below them the newest alerts.
  - If the Auditor server cannot be reached, the page and the dashboard say so. They do not show "no alerts". The dashboards of the Investigating Officer, the Team Lead and the analyst show the same short note, "Integrity alerts cannot be shown": until the server answers again, a case that is not marked "On hold" may still be on hold.
- **After a change was found:** you and the Auditor open the emergency account and put the right values back from the Auditor's copy (installation guide, section 13).
- **Hold release:** the Auditor writes the incident record and signs first. Until then the page says it is waiting. Then the page shows the account, session, cause and restoration as they are signed. Tick that you agree and select **Sign with DSC and release the hold**. The signing program shows the record before it signs. The case stays on hold until you have signed. The answer stays on the screen; select **Refresh** to read the alerts again.
- **User changes:** the Super Admin proposes a change to a user, role or certificate. Your dashboard lists it under "Waiting for your signature" as "User change". Open it, check the user ID, name, role, certificate fingerprint and whether the account stays open, then select **Confirm and sign**. The signing program's window shows the same. No user can have the user ID `auditor-server`, in any letters: the Auditor server signs under that name.
- **Turnaround figures** and **rejections by unit:** open **Figures** in the menu (see **Figures** below).
- **Amended report:** open the case from **Dashboard** (**Items**, or **Reopen** for a closed case).
  1. Under **Reopen for an amended report**, choose the items to examine again and give the reason.
  2. Select **Sign with DSC**.
  - Only items that had a released report can be chosen. A case on hold, or with items partly returned, cannot be reopened.
  - You cannot reopen a case for which you were the IO.
  - The chosen items go back to the analyst who was assigned to them. An officer named only for re-sealing does not sign the amended report. The other items do not change.
  - The analyst signs a new report file and states **What changed in this version**. A file signed for the case before the reopening is refused as the new report, and an earlier report is refused as the tool log. If the tool was not run again, name the same tool log as before. The Team Lead and you review it, and you release the case again.
  - Until then no correction is possible for the case. The IO keeps the last released report.
  - If the analyst has left or is absent, the Team Lead names another analyst for the item: **Team** → **Change analyst**. The device need not come back. The new analyst examines the stored image, signs the amended report in his or her own name and states what changed.
  - The analyst who has a reopened item can reveal its lock PIN again from **My queue**.

- **Retention period:** the last day on which the files of a case are kept.
  1. Open the case from **Dashboard** (**Items**, or **Reopen** for a closed case).
  2. Under **Retention period**, choose the day, give the reason and select **Sign with DSC**.
  - The day is the last day, in IST, on which the files are kept. It must be after today.
  - You can make a period longer. You cannot make it shorter.
  - There is no default period. The laboratory's own rules decide it.
  - It can be set from acceptance on, also for a closed case. A case on hold takes no action.
  - The day does not erase anything by itself.
- **Erasure of the files of a case:** only for a closed case that is not on hold. The Lab Manager orders it and a Team Lead signs next.
  1. Open the case from **Dashboard**. Under **Order erasure of the files**, choose the ground: **The retention period is over** or **Court order**.
  2. For a court order, type its number and attach the order.
  3. Give the reason. Choose what is to be done with the media (clear, purge or destroy, after NIST SP 800-88), who does it, and the Team Lead.
  4. Select **Sign with DSC**. The Team Lead finds the order under "Waiting for your signature" and signs.
  - "The retention period is over" is accepted only after the last day kept, in IST. The day must also be over by the clock of the Auditor server: before that, and while the Auditor server cannot be reached, the order cannot be signed. If this happens although the day is over, tell the administrator: a clock may be wrong.
  - Nobody who worked on the case signs the order: not its Investigating Officer, not an analyst who received, imaged, reported or re-sealed its items. The Lab Manager must also not be the person who did its technical review.
  - An acting officer cannot order or sign an erasure.
  - The order cannot be taken back. The case shows **Erasure ordered** and cannot be reopened.
  - The files are removed when the administrator runs the erasure command. Downloads are refused from the moment of the order.
  - The case page says how many files of the case are still in the storage. It says that the files are erased only when none is left. When the storage cannot be read, for example because its disk is not mounted, the page says that the files cannot be counted.
  - A file that another case also names stays until that case is erased too.
  - While a case is on hold, no file of it is erased. The Auditor reports a file of it that goes missing, also after an erasure order.
  - An order given on the retention period before the period was over counts nowhere. The Auditor reports the files as missing if they are removed.
  - The court order itself stays with the record. It is not counted.
  - The record of the case, the signatures and the fingerprints stay. A court package can still be made. It holds no file and says that the files were ordered to be erased.
  - To register one of these files again for a new case, attach the file again. If you do not, the page says that the file is no longer stored, before you sign.
  - The system does not clear or destroy a disk. The person named in the order does that.

### Figures
1. Open **Figures**. It shows the present month of India Standard Time.
2. Choose another month to see it.

- **Turnaround:** the average time from the submission that was accepted to the first release of the report. It counts in the month of that release.
- **Time at each step:** how long cases stayed at each step. A stay counts in the month in which it ended. A step that is still going on is not counted. The work on an amended report is counted too.
- **Cases sent back:** each rejected submission, by the unit that registered it, with the reason.
- The figures are counted from the ledger. They name no officer.
- **Charts:** under the table of the time at each step, and above the list of cases sent back, bars show the same numbers. Each bar has its number in words beside it.
- **Monthly report:** choose the month and select **Print the monthly report**. Your browser prints the page or saves it as a PDF. It holds what the page shows, with the month and the time of printing. It is not signed.
- Each time the figures are opened, the audit log records it.
- The figures are worked out for one request at a time. If the page says that they are being worked out, try again in a moment.
- If a stored record of a case cannot be read, the page shows no figures and says so. Tell the Auditor.

### Validation record of the system
Before the system is used for casework, you approve a validation record on paper. It is not a page of the system.
1. The person who builds the release runs `make validation-record` on a clean copy of that version, on the build computer. It runs every test, the acceptance run and the load test, and takes about 45 minutes; do nothing else on that computer. It writes `validation/<version>/validation-record.html`. Open it in a browser and print it.
2. A record marked **DRAFT** is not for signature.
3. Read section 2 (summary), section 3 (what was not checked), section 4 (tests that did not pass), section 6 (known limits) and section 7 (open questions).
4. In section 5, **Passed** means that every test that names the requirement passed. Any other wording says what is missing.
5. Mark your decision and sign section 10, after the person who ran the tests and the person who checked the record.
6. Keep the signed paper together with the result files of the same folder, `run.json` among them. Section 9 prints the fingerprint of each. The tool cannot tell whether `run.json` was changed before the record was made; the signatures answer for that.
7. A new version of the system needs a new record.

## 4. Team Lead
Forgotten password or lost phone: select **Forgot password or lost phone?** on the sign-in page (section 1.0a).

*Assigning analysts, change of analyst, naming an analyst for re-sealing and the technical review are built.*
- **Assign analyst:** assign an analyst to each item. The list shows each analyst's name and user ID, so two of one name can be told apart. Items of one case can go to different analysts. The screen shows each analyst's open items. Sign with your DSC. One click on **Sign** may cover items of several cases, with every item listed; each case gets its own signed block. If any case in the click cannot be assigned (for example the person named is not an active analyst), nothing is saved for any case, and the screen says which case failed. A case on hold is listed as On hold, and no analyst can be chosen for it until the hold is lifted.
- **Change of analyst:** **Team** → **Change analyst**. Choose the new analyst for the item and sign. The present analyst is shown with his or her user ID and is not in the list; another of the same name is. Each item is changed on its own. It is offered until the report of the item is signed.
  - If nobody has received the item yet, you sign alone.
  - If it has been received, you, the present analyst and the new analyst sign the same record. If the present analyst cannot sign, tick **The present analyst cannot sign** and write the reason; you and the new analyst sign.
  - This stays so for every later change of that item.
  - The new analyst checks the seal (or the fingerprint of an uploaded file) again before going on.
- **Re-sealing by another analyst:** if the analyst of an item is absent at re-seal, another active analyst is named for the item, with a reason per item. Only the named analyst can then re-seal it. This does not give that analyst the report: if the case is reopened, the analyst who was assigned signs the amended report.
  - **Team** → **Released cases to be re-sealed** → **Name an analyst for re-sealing**. Tick the items, give each reason, choose the analyst, and sign.
- **Technical review:** **Technical review** → **Review**. It is offered when every item has a signed report. Approve, or return items with a reason for each. The approval lists every item with the report it approves. Under **Files** you can get a copy of each report and tool log. You cannot review a report you wrote, a case in which you signed a difference on an item, or a case that you registered or held as IO. This also holds when you act as Team Lead.
  - You also cannot review a case if you were ever the analyst of one of its items (you signed its receipt, or were named its analyst after the case was reopened), even if another analyst has it now. The page says so. Another Team Lead does the review. If there is no other, the Super Admin appoints an analyst who had no part in the case to act as Team Lead, and the Lab Manager confirms; the appointment is for an absence, so it may start the same day, and the rights begin when the Lab Manager confirms.

## 5. Analyst
Forgotten password or lost phone: select **Forgot password or lost phone?** on the sign-in page (section 1.0a).

*Your queue, receipt, imaging, the report, re-sealing and revealing a lock PIN are built.*
- **My queue:** your items, sorted by priority and then by legal due date.
- **Receive:** open the item from your queue. Type the seal number you see and say whether the seal is intact. One signature covers all devices.
  - **Uploaded file:** each has its own card. Also read your copy of the file; its fingerprint is compared with the one registered. Each file is signed on its own.
  - **Mismatch:** if a seal number or a fingerprint differs, the page offers to record the mismatch. You sign the registered and the found value. The signing program compares the found value with the file you picked, and shows the registered value as **not checked by this program**. No further step can be taken until the Lab Manager decides.
  - **Broken seal with the right number:** answer **No** to the seal question. Write what you see and attach at least one photograph, then sign the receipt. The item waits. You cannot image it until the Lab Manager decides.
  - Only the analyst assigned to the item can receive it.
- **Imaging:** **Examinations** → **Open**. Read the image, then read it again after verification, and sign. The signing program fingerprints both on your computer; the images are not sent to the server. If the two differ, you sign a mismatch. After you sign, the same page shows the next step, the report of the item, under the words of the answer.
- **Lock PIN:** **My queue** shows a **Reveal lock PIN · Sign** button for each of your items whose PIN can be shown now: you have received the item, your report on it is not signed and the case is not on hold. **Next step** is the first item in the queue on which you can do something now.
  - Select the button on your own item only. The reveal is a signed click and is recorded. The value is shown once. It is cleared when you select **Hide**, leave the page, or after 60 seconds. A pattern is shown as its dot numbers in the order drawn; the dots are numbered 1 to 9, row by row from the top left. If the system says the reveal was saved but the PIN could not be read, tell the administrator.
- **Report:** on the same page, attach the report and the tool's own log as a separate file, name the tool and version, and sign. Both files must be PDF, JPEG, PNG or raw image files: a plain text log is not taken.
- **Re-seal:** after release, on the same page, give the new seal number, attach the impression of the new seal, record the condition with a photograph, and sign. Each item is signed on its own. An item marked "Not examined" is re-sealed too. An uploaded file is not re-sealed. The new seal number must not be one already used in the case.
- **Time of signing:** send a signed step at once. The system refuses one signed more than 11 minutes before it is saved, more than 60 seconds ahead of the server's clock, or before the latest record of the case. Sign it again. If it is refused again, ask your administrator to check the clock of your computer.

## 6. Auditor
Forgotten password or lost phone: select **Forgot password or lost phone?** on the sign-in page (section 1.0a). Do it for the main system and for the Auditor server apart, each on its own pages.

You sign in on the Auditor server, at its own address, with your user ID, a password and authenticator code kept only there, and your DSC. It works even if the main server is down. The first time, select **First sign-in? Set your password and authenticator** (installation guide, section 10.2).

- **Integrity checks:** the checks with their results, the last full check and the last comparison, the next full check and the difference of the main server's clock. A comparison that matched says nothing about what only the full check looks at, so read both. The pages of checks, ledger and alerts are read again every 30 seconds while you use them. **Run check now** asks for a full check at once. The evidence files are read once a night, not by this button.
- **Hash-chained ledger:** the blocks of the Auditor's copy, the newest first, with who signed each. Nothing can be changed here.
- **Changes to users:** the Notices page lists every confirmed change of a user, role or certificate from the Auditor's own copy, the newest first, with who proposed and who confirmed it. A replaced certificate is marked **Certificate replaced**, with its new fingerprint.
- **A new certificate and, within 7 days, a reset or a new password or authenticator** of one account raise the alert **A new certificate and a reset or change of sign-in within 7 days**: together they give another person all that is needed to work as that user. A reset counts before or after the certificate. A password or authenticator set by the officer counts after it. Ask the officer.
- **A password was set up again without a reset:** an officer's password and authenticator were set a second time, and no two persons had reset them. Ask the officer, and have the administrator of the main database explain it.
- **A change of an Auditor is an alert:** a new user with the role Auditor, a new certificate, a change of role or activity and a reset of sign-in of an Auditor each raise the alert **The record of an Auditor was changed**. The alert names the block, the user and who proposed and confirmed. If you did not expect it, tell the head of the laboratory and the named person of the Auditor server.
- **Alerts:** every alert, with the older ones under **Show older alerts**, and the notices of the database below them. Open one to see each record that differs: the value in the Auditor's copy and the value found. A database command alert shows the account, the computer and the command without its values.
- **Release a hold:**
  1. Put the original back first (with the Lab Manager, installation guide, section 13). For an evidence file, the good file is put back in the storage.
  2. Open the alert and select **Open incident record**. Write the account used, the session, the cause and how the original was put back. Leave the account and the session empty when there was none, for example for a changed file or a restored Auditor server. Select **Save the record**.
  3. Tick that you have read the record and select **Sign with DSC and release the hold**. The server refuses while the difference is still there: a full check must have run after the hold, and a changed file must have been read again and found good.
  4. The Lab Manager then signs on the main server. The hold ends only then.
  - If an officer who signed was switched off meanwhile, the server says to prepare the release again.
  - **Work goes on, signatures missing:** the hold ended by itself after records lost in a restore were put back. Write the incident record and sign as above. The incident stays open until both have signed.
  - After a restore of the Auditor server, wait until the lost records have arrived before you prepare the release.
- **Audit log:** every action and refused attempt, with filters for date, role and result. Select a time to see the details of the entry. Nothing can be edited.
- **Verify a case:** write the case reference and select **Check this case**. The Auditor server checks that one case from its own copy. You see five results, each with its time: the blocks, the signatures and receipts, the proof against the last checkpoint, the case tables of the main server and the files.
  - **Not checked** means that nothing is known about that part. The reason is written below it, for example that the main server could not be read. A part that was not checked is not a match.
  - What differs is named below, and raises an alert and a hold as the other checks do.
  - Files that a valid order erased are said to be erased.
  - One case is checked at a time. You may leave the page; the result stays until the next check or until the Auditor server is started again. That the check was made, and how many differences it found, stays in the audit log. A check whose entry cannot be stored is shown as one that could not be finished.
- **Audit reports:** choose the first and the last day, then select **Show the report**. **Print this report** prints it in black on white.
  - The days are days of India, both counted in full. A period is at most one year.
  - It shows the checks and the times without one, the alerts by kind, the holds with who signed each release, the incidents, the monthly comparisons of the clock and the months without one, the maintenance windows, the checks of stored files, and the checkpoints.
  - It names the period, when and by whom it was made, and the program version. **It is not signed.**
  - Making a report is written to the audit log.

**On the main system:** to confirm a change to the Lab Manager's account or a Super Admin's record, sign in to the main system and open **Integrity checks**. It lists the user changes that wait for you.

**Setting up the Auditor server** (its administrator, once). Built: the program receives blocks, checks the signer, the action, the state and the time of each, and answers with a receipt. It refuses a block that fails, and marks a receipt "late" when only the time or the revocation list is at fault. Each late block is also stored as an alert that names it.

Also built: every 30 seconds the program compares the main database with the Auditor's copy, and every hour it checks everything and signs a checkpoint. A difference, no finished comparison for 60 seconds, or no finished full check for 3 hours, is stored as an alert on the Auditor server. The alert names the block, or the record and field, with the right value and the value found. When a new list of cancelled DSCs is loaded, the next hourly check looks at every stored signature again. A certificate that was cancelled before a record was saved is named, even if the list came later. Such a list that arrived after the record was receipted puts nothing on hold; the alert says **withdrawn by a later list** and names the records, so that the officers can decide what to do. The case still opens, work on it goes on and its court package can still be made. An officer whose DSC is cancelled can sign nothing new.

**Holds.** When a check finds a difference, the program puts the case on hold at once. A difference that belongs to no single case puts the whole ledger on hold. So does a difference that names a case the Auditor does not know, differences in more than 50 cases at once, and a record, value or table of the main database that cannot be read. The main server then refuses every step. The hold ends only when the records are right again, an incident record is written, and the Auditor and then the Lab Manager have signed the release. An evidence file that is changed, missing or cannot be read also puts on hold every case that names it. If the storage holds none of the files at all and not its mark, the alert says that the storage cannot be read, and nothing is put on hold: check that the disk is mounted. When an alert about the database log, or about a case that failed its check, is stored, the full check starts at once, without waiting for the hour.

Also built:
- **Audit log.** Every action and every refused attempt is recorded with the user, role, computer, time and result, and kept on the Auditor server. An entry that is missing, or that has waited more than 5 minutes, is an alert. So is a record that waited more than 5 minutes for the Auditor's receipt, once for one outage. So is a flood of attempts so large that the log begins to count them instead of recording each one.
- **Backups in the audit log.** Each backup of the main server appears as `backup.made`, with its name, size and SHA-256. The person who restores or drills it takes the SHA-256 from there.
- **Stored files.** Every night the Auditor server reads stored files again, so that each is read at least once in 30 days. A changed, missing or unreadable file is an alert and a hold. The files of a case on hold are read every night. If no check of the files has finished for 48 hours, that is an alert too. **Integrity checks** shows when the last one finished.
- **Second copy of the files.** Server 1 copies new files every night to a second store. The Auditor server reads that store too. A copy that is missing after 36 hours, changed or unreadable is an alert.
- **Clocks.** A difference of more than 60 seconds between the two servers is an alert.

Also built: the program watches the command log of the main database. An alert is stored for a sign-in or command that is not the ordinary work of the system's own programs, and when the log stops or loses records. It names the account, the computer and the command, with all values removed. An alert is also stored when case or user data is changed without a ledger record, even by a program that uses the system's own account and name. Reading rows in that way is not seen, so keep that password safe. A Super Admin's sign-in and health queries are kept as notices.
1. Create an empty PostgreSQL database and run `cms-auditor install -db <superuser address of that database>`. Set the service password with psql's `\password cms_auditor`.
2. Make the signing key (ECDSA P-256, PKCS#8) and the server certificate. Keep both keys readable by their owner only.
3. Write the configuration file, also readable by its owner only: `listen`, `database`, `signing_key`, `tls_cert`, `tls_key`, `main_fingerprint` (SHA-256 of the main server's certificate), `dblog_listen` and `dblog_fingerprint` (the address and certificate for the database log), `roots` and `main_database` (the main database, read only; see the installation guide).
4. Run `cms-auditor serve -config <file>`.
5. Give the main server the public half of the signing key and the fingerprint of this certificate.
- **Integrity checks:** the hourly result for the whole ledger, and immediate checks.
- **Hash-chained ledger:** the latest blocks and their codes.
- **Alerts:** a live alert within 60 seconds of any database command that is not from a service account, with the changed block, the case affected and linked activity. An alert raised out of hours is shown at your next sign-in.
- **The protection of the records:** at each comparison the Auditor server also checks that nobody was given the right to change an add-only table of the main database and that its triggers are on. If not, the table is named with the field **add-only protection**, and the whole ledger is put on hold. The same happens when the database holds something that the program did not make and that could get around this: for example a rule, another trigger, a child table, a new function or an extension. What belongs to no table is named **database**.
- **Incidents:** the record of what changed and how it was restored. You write the database account, session, cause and how it was restored. Sign first; the Lab Manager signs after you.
- **Audit log:** every action and attempt, read-only. You can export a signed copy.

### Maintenance window (Auditor and Lab Manager)

Used for a software update or a planned restore.

After you sign here, on the incident page or under **Time comparison**, the message that it was saved stays on the screen. Select **Refresh** to read the page again.

1. The Auditor opens **Maintenance** on the Auditor server's pages, writes what the work is for, who does it, the versions or migrations (for an update), the planned start and the planned end (at most 4 hours later), and selects **Sign with DSC**. The Auditor who writes the plan is the one who signs it first.
2. The Lab Manager, on the main server, reads the strip at the top of the page, ticks that he or she agrees, and selects **Sign with DSC**. This must be done before the planned start. The tick counts for the window that was shown when you set it: if another window takes its place, read it and tick again.
3. While the window is open, every page of both servers shows who is working and until when. No case action can be saved. A case can still be opened and read. A released report cannot be downloaded, because a download is recorded. The main server is not compared with the Auditor's copy. Everything else is still checked.
4. To end it early, the Auditor selects **Sign the end of the window with DSC**, then the Lab Manager signs. Otherwise it ends at the planned end.
5. A full check runs. The list under **Maintenance** shows when it matched. A change made inside the window is then alerted and the case is put on hold.
- The list also shows what was kept as entries and the commands of the emergency account. Read them.
  - A command that is not a statement of a migration of this release says so, and is listed first. The tables and accounts it names are listed with it. A command typed by hand is marked in this way, and so are the few commands that `migrate` sends besides the migrations.
  - A **DO block** that cannot be read is marked as such. Ask who ran it and why.
  - **Not recorded** is said of a command that was kept before the program marked commands. It is not known whether it was a statement of a migration.
  - **Not fully readable** means that the record does not show all that the command does. These are listed first. Such a command is longer than is kept or was cut on the way, could be read in two ways (a name written with codes, for example), or makes or replaces a function, procedure, trigger, event trigger or rule. Ask who ran it and why. A command whose text was cut also raises an alert, inside a window too.
  - The page and the audit report show at most 1000 commands of one window. Then they say how many more there are, and an alert is raised. All are kept in the Auditor's database.
- If a case is on hold when the planned start comes, the window does not start. The list shows that it ended for that reason. It is closed by a full check that matches.
- If both signed and the main server has not saved the text in the ledger after 60 minutes, an alert says so.

A window cannot be opened while a case is on hold, while an earlier window is not closed, or for a time that has passed.

### Change of the Auditor server's key (Auditor and Lab Manager)
Used every few years by plan, and after the key was lost or stolen.

1. The person for the Auditor server makes the new key and starts the server with it (installation guide, section 9a).
2. The Auditor opens **Maintenance** on the Auditor server's pages. The card **Signing keys** shows each key, the records it counts for, and the fingerprint of the new key. Write that fingerprint on the installation paper.
3. The Auditor selects **Sign the change of key with DSC**. After a loss or theft, choose the reason first.
4. The Lab Manager opens **Alerts** on the main server. The card **Signing keys of the Auditor server** shows the new fingerprint. Compare it with the paper, tick, and select **Sign with DSC**.
5. The main server saves the change within a few seconds. The card then shows both keys and their records.
- Receipts and court packages made before the change still pass.
- After a **planned** change, officers' computers need nothing. Either fingerprint passes a court package.
- After a **loss or theft**, each officer's computer needs the new key. Until then it warns and accepts nothing from the new key. A court package made afterwards passes only with the new fingerprint.
- While the old key is lost, records are saved but get no receipt, so no report is released or exported.

- A planned change is refused while any record waits for its receipt, as during a hold. Release the hold first.
- When a planned change is recorded, the card **Signing keys** says that the old private key can be destroyed. Do not destroy it before.

### Monthly comparison of the clock (Auditor)
1. From the 1st to the 7th, the pages remind you when last month has no record.
2. Open **Time comparison**. Write where you read the time, and the time read there. At the same moment select **Note the server time now**.
3. Select **Sign with DSC and record**. Sign no later than 60 minutes after writing.
- A difference of more than 60 seconds raises an alert.
- If no record is made by the 7th, an alert is raised.
- If the Auditor server was off for some months, one alert names every month that has no record.
- Last month can be made up for once, from the 1st to the 7th.

## 7. Administrators
Forgotten password or lost phone: select **Forgot password or lost phone?** on the sign-in page (section 1.0a).

*Built (M2, M7, M9).*
- **Super Admin:** manages users, roles, and system and database health. **Roles** shows, read only, what each role may do and may never do, and which actions need two persons. **System health** shows figures of the main server: whether the database can be reached and its size, free disk space, the version, when the Auditor server last answered and the clock difference, how many records wait for its receipt, and the age of the lists of cancelled certificates. It shows no case. "Not known" means that the server cannot tell. **Backups** shows when the last database backup and the last nightly copy of the evidence files of the main server ended, and whether they succeeded. A warning is shown when a run is missing, failed or older than 26 hours: tell the named server person the same day. The page does not show the backup of the Auditor server. Your database account can only view health figures; it cannot read or change case tables, and any such attempt is refused and raises an alert. To see the figures, sign in through the access gateway (below): `ssh -t <your name>@<gateway> database`. Then run `SELECT * FROM public.cms_health();`. The database refuses your own computer. You see the size of the database, the sessions now, the most sessions allowed and the running time. To change a user, role or certificate, **propose** the change on **Users** → **Propose a change**: choose the user or **New user**, fill in the name, role and account, attach the certificate file for a new user or certificate, and sign. The file is a PEM file that holds the officer's certificate **and** the certificate of the authority that issued it (the officer's first). A file with the officer's certificate alone is refused. The Lab Manager must confirm it. A change to the Lab Manager's account is confirmed by the Auditor. A change to a Super Admin's record is proposed by the Lab Manager and confirmed by the Auditor. A proposal that another change has overtaken is refused; propose it again. You cannot open any case: the attempt is refused and recorded. You cannot open your own activity log: the main system does not show the log to anyone.
- Both need a DSC token.

### Working through the access gateway
Administrators reach the servers and the database only through the gateway. **Everything you type and see is recorded** and copied to the Auditor server.
1. From your own computer: `ssh -t <your name>@<gateway> server` (or `storage`, or `database`). Server administrators have `server` and `storage`; database administrators have `database`.
2. In `database` you are asked for your database password. It is not recorded. Type it only after the question appears.
3. In a session, never type a password unless the screen asks for one. A password typed without a question is recorded.
4. Type `exit` (or `\q` in the database) to end.
- A direct connection to a server or the database is refused. To check it, run `cms-server gateway-check` (installation guide, section 15.7).
- Do not show case data on the screen: it would be in the recording.

### Reading the recordings (the Auditor server's named person)
1. On the Auditor server: `cms-auditor recordings -config <file> <new folder>`. It lists each session: its name, the administrator and whether it ended.
2. Replay one: `sudoreplay -d <new folder> <name>`. List them: `sudoreplay -d <new folder> -l`.
3. Delete the folder afterwards. The Auditor server keeps the recordings.
- A gateway that stops, a recording that is missing, changed, cannot be read or never ends is an alert on the Auditor's pages.

### Opening a backup (Lab Manager and Auditor)
The key that opens the backups is with you. Without it no backup can be opened.
1. Take a computer with `cms-server` and an encrypted disk.
2. Run `cms-server backup-open -key backup-server1.key -in <the backup file> -out cms.dump`.
3. A message "the backup was not opened" means the file was changed, cut or renamed, or the key is wrong. No dump is written.
4. The restore is done by the named server person (installation guide, section 13). Delete `cms.dump` afterwards.

### After a restore of the main server
When the main server is restored from a backup, the named server person puts the newer records back from the Auditor server (installation guide, section 13).
1. Until the hold ends, no step on a case is accepted. It ends by itself when every record is back and the Auditor server's full check matches. The pages then say **Work goes on, signatures missing**.
2. Lab Manager and Auditor: you still sign the incident, as after any hold. The page can ask for your signature more than once: once for the whole ledger and once for each case held. The alert stays until you have signed.
   - If anything else differs, or another hold stands, the hold does not end by itself. It is then released only by your two signatures.
   - This is not a release. The court package, its certificate and `cms-verify` say that the signatures are missing.
3. Every officer signs in again. Look at your last actions. Do a missing one again.
4. You may have to **set your password and authenticator again**, if you set them shortly before the restore. The server person tells you.
5. A case that was typed but not registered is gone: type it again. An upload that no record names yet is made again.
6. The lock code of a device that was entered shortly before the restore may be gone. The server person names the item.

### Restore drill (Lab Manager and Auditor)
A drill shows that a backup can be restored. It uses a spare computer and changes nothing on the servers.
1. Bring the private key to the named server person, who runs the drill (installation guide, section 13.1).
2. Read the report together. It begins with `Result: PASSED` or `Result: FAILED`.
3. Sign the form of section 13.1. Take the private key away again.
4. A failed drill: keep the backup file and record the reason as an incident.

**Old backups** are removed by the nightly job of each server: kept are all of the last 90 days and one of each month for a year. No officer does anything for this.

The page **Backups** of the Super Admin shows a failed or missing backup of the main server. No alert is raised, and the backup of the Auditor server is not shown. The named server person of each server looks every working day.

## 8. Checking a court package (courts and defence experts)
*This section is for a person who has never used the system.*

**What the system is.** A police forensic laboratory records every step on digital evidence in a hash-chained, add-only ledger with an independent auditor. Each entry is a **block**. A block holds the fingerprint of the block before it. A second server, the **Auditor**, keeps its own copy and signs what it holds.

**What you receive.** A **court package**: one ZIP file about one case. It holds the case's blocks, the released reports, a timeline in plain words, a draft certificate, every incident on record, and the proofs that tie them together. `README.txt` in the package lists each file.

**What you need, and where to get it.** Never take these from the package.
- The program `cms-verify` (Linux) or `cms-verify.exe` (Windows). It is one file, with nothing to install.
- The signed paper from the installation of the system. It gives the fingerprint of the Auditor's key, of the root certificate and of the program.
- The paper must reach you apart from the package. Never take a paper that travels with the package, or that the sender of the package gives you with it: whoever made a false package could make a false paper for it.
- The fingerprint of the root certificate does not have to come from the laboratory. It is the certificate of the root authority of India, the Controller of Certifying Authorities (CCA). You can take the certificate from the CCA itself and work out its fingerprint: `openssl x509 -in <root certificate> -outform DER | sha256sum`.

**How to check**
1. Use a computer of your own. It needs no network.
2. Check the program first. Linux: `sha256sum cms-verify`. Windows: `certutil -hashfile cms-verify.exe SHA256`. The result must be the one on paper.
3. Run, with the two fingerprints from the paper:
```
cms-verify -auditor <Auditor's key> -root <root certificate> package.zip
```
   Give `-root` once for each root certificate on paper. A folder with the unpacked package also works.
   **Check the ZIP file exactly as you received it.** If it was unpacked and zipped again, or changed by any program, the check fails and says so.
4. If you have obtained a newer list of cancelled certificates yourself, add `-crl <file>`. Give `-crl` once for each list. Every list is judged by itself.
   - A `NOTE:` line names each list that does not take the place of the one in the package, and why: it is older, it may be only one part of a list, or it is of another authority. A cancellation that an older list or a part names still counts.
   - **A cancelled authority.** The package does not hold the list of the root authority. A `NOTE:` line says so where an officer's authority is not itself the root. Get the root's list and give it with `-crl`.
   - **A certificate that has expired.** An authority may leave an expired certificate out of its later lists. A `NOTE:` line says so. Such a list shows nothing about that certificate: get a list issued before the date in the line, and give it with `-crl` as well.

**Reading the result**
- `RESULT: PASSED`: every check passed. Each `PASS:` line says what was checked.
- `CHECKED:` names the case, the number of blocks and the time at which the Auditor stated them. Compare them with the package you expect. Keep this line with the result.
- `RESULT: FAILED`: each `FAIL:` line names the file and what is wrong. All faults are listed. One fault can cause others: after a missing block, later steps appear out of order.
- `NOTE:` lines are not failures. Read them. For example, the Auditor marked a block as received late.
- If the program says the check could not be made, nothing was checked.

**What a pass shows**
- The case's blocks are all there, in order, and are those the Auditor signed.
- Each custody or decision step carries a valid signature of the officer named.
- The released reports, the timeline, the draft certificate and the incidents match the signed records.

**What a pass does not show**
- That what an officer wrote or examined is correct.
- Anything about the lines a person filled in or signed on paper. The program compares `certificate.txt` only as the system wrote it.
- Anything about the evidence before it was first recorded.
- Who performed a step that carries no signature (comments, downloads and the like). A `NOTE:` line gives their number and the timeline says which these are.
- That no newer block was added after the time in the `CHECKED:` line.
- That a certificate was not cancelled later from a date before the signature, unless you give that list with `-crl`.
- The checks of the content of each step, such as whether a named officer held a role, were made by the Auditor when it received the step. The program does not repeat them.

**A case whose files were ordered to be erased** passes without reports. A `NOTE:` line says that the files were ordered to be erased. The certificate and the timeline give the ground.

**Making a package (laboratory).** The Auditor server records each package and printed certificate in its own audit log, with the number of blocks and the newest code of the case that was given out. The package is made for a released case, for the Lab Manager or the case's Investigating Officer. It is refused while the case is on hold, while a check of the case fails, or until the Auditor has checked every block of it (its next full check; a try that is too early asks for one).

## 9. Status words
| Shown | Means |
|---|---|
| Erasure ordered | The files of the case were ordered to be erased. The case page says how many are still stored. The record stays |
| ✓ Completed / Matches | Done, or the check passed |
| ◌ Examination / In review | Work in progress |
| 🕒 Awaiting | Waiting for the next person |
| **⊘ Refused** | The action was not allowed; it is recorded |
| **⚠ Mismatch** | A check found a change |
| **⏸ On hold** | No work allowed until the incident is released by the Auditor and the Lab Manager |
