// Sentences and words that the server says in English and a page shows (server/internal/api, internal/auditor). The
// server stays as it is: the page translates what it knows, and shows the rest as sent. Text that an officer typed
// is never passed through here.
import { m, t } from "./i18n";

export const SERVER_SENTENCES = [
  // The priority of a case where the server's code is shown as it is.
  m("critical"), m("urgent"), m("routine"),
  // The fields of the forms and their rules (refuse.go).
  m("Case reference"), m("Date registered"), m("Unit"), m("Nature of offence"), m("Examination required"), m("Police station"),
  m("Sections of law"), m("Forwarding court"), m("Was this matter pending before 1 July 2024?"), m("Priority requested"), m("Reason"),
  m("Legal due date"), m("Reason for this date"), m("FIR number"), m("FIR date"), m("General Diary number"), m("General Diary date"),
  m("Court order number"), m("Court order date"), m("Mark"), m("Seal number"), m("Seized on (IST)"), m("Place"), m("Seized by"),
  m("Make"), m("Model"), m("Colour"), m("Serial number"), m("MAC address"), m("Account ID"), m("Power"),
  m("Flight mode or shielded bag"), m("Battery level (%)"), m("Visible damage"), m("SIM card present"), m("Memory card present"),
  m("Photographs"),
  m("It may have only plain letters, digits and signs."),
  m("It looks like 311/2026: no leading zero, and a year from 2000 to this year."),
  m("It may have only letters, digits and - / . _ with no spaces."),
  m("It is 15 digits, and the last one is a check digit that must be right."),
  m("It is six pairs of 0 to 9 and A to F, separated by colons."),
  // Saved drafts, installation, set-up of a sign-in, and the Auditor's pages.
  m("You have more than one saved draft of this case, so it is not known which device lock PIN or pattern is meant. Load the page again, open the right draft from My cases and sign there."),
  m("installation has ended"),
  m("the certificate is not accepted: it must be an officer's signing certificate of an installed root, within its dates and not cancelled. If an authority under the root issued it, the token must also hold the certificate of the authority that issued it"),
  m("the officer and the role are needed"), m("say what is to be set: password or authenticator"), m("the new password must differ from the old one"),
  m("Choose the first and the last day of the period."), m("The last day is before the first day."),
  m("A report is of at most one year. Choose a shorter period."), m("The period has not begun."),
  m("A case is being checked. Wait until that check has finished."),
  // The dashboards and the steps of an analyst (lists.go).
  m("The Auditor server cannot be reached, so it is not known whether a case is on hold."),
  m("Examination report signed"),
  m("Not examined"),
  m("Assigned to you"),
  m("Receive the item"),
  m("Image and check the fingerprint"),
  m("Sign the report"),
  m("Reviews and release"),
  m("Re-seal the item"),
  m("The evidence did not match what was registered. Tell the Lab Manager."),
  m("on"),
  m("off"),
  m("not applicable"),
  m("flight mode"),
  m("shielded bag"),
  m("none"),
  // Refusals shown after "The server did not accept this." (refuse.go, setup.go).
  m("A maintenance window is open. No action can be saved until it ends."),
  m("This list has the Super Admin's signature. A Lab Manager must confirm it."),
  m("give user.proposed with a record, or user.confirmed with a proposal"),
  m("this step has expired or was already sent; prepare it again"),
  // The steps still ahead of a case in its custody history (timeline.go).
  m("Correct the case and submit it again"), m("Acceptance by the Lab Manager"), m("Assignment to an analyst"),
  m("Receipt and imaging of the items"), m("Examination report"), m("Final review and release"), m("Download of the report"),
  m("Re-sealing of the items"), m("Return of the items to the officer"),
  // The change of the Auditor server's key (keychange.go).
  m("Records wait for their receipts. Release the holds first, then prepare the change."),
  // The checks of one case on the Auditor server (verify.go).
  m("The receipts that the main server keeps were not checked."),
  m("Not checked: no checkpoint has been signed yet. The hourly full check signs one."),
  m("Not checked: the main server could not be read."),
  m("Not checked: a maintenance window is open."),
  m("Not checked: a maintenance window opened or ended during the check."),
  m("Not checked: no evidence storage is set on this server."),
  m("Not checked: the list of files could not be read from the records."),
  m("Not checked: the evidence storage could not be read."),
  m("The records of the case name no file."),
  m("Not checked: the copies in the second store. The nightly check reads them."),
  // What each role may do and what needs two people (roles.go).
  m("Accept a case"),
  m("Change the Investigating Officer"),
  m("Register a case"),
  m("Reject a case"),
  m("Reopen a released case"),
  m("Send a rejected case again"),
  m("Set the retention period"),
  m("Add a comment to a case"),
  m("Order the erasure of the files of a case"),
  m("Return items from the final review"),
  m("Record the imaging of an item"),
  m("Keep an item in the laboratory"),
  m("Record a mismatch"),
  m("Mark an item as not examined"),
  m("Change the analyst of an item"),
  m("Name an analyst for re-sealing"),
  m("Allow work on an item with a broken seal"),
  m("Assign an analyst"),
  m("Receive items"),
  m("Re-seal items"),
  m("Sign for returned items"),
  m("Correct a record"),
  m("Download the released report"),
  m("Release a report"),
  m("Sign a report"),
  m("Approve a technical review"),
  m("Return items from the technical review"),
  m("Reveal the lock PIN of an own item"),
  m("Record the monthly comparison of the clock"),
  m("Release a hold"),
  m("Write an incident record"),
  m("End a maintenance window"),
  m("Open a maintenance window"),
  m("Sign in and out"),
  m("See whether a maintenance window is open"),
  m("See the dashboard of the own role"),
  m("See what waits for your signature"),
  m("See your reminders"),
  m("Prepare and save records"),
  m("Refuse to sign what waits for you"),
  m("Upload files for a case"),
  m("Keep unfinished cases as drafts"),
  m("Open a case and its custody history"),
  m("Find a case among those the officer may open"),
  m("Open the items to be received"),
  m("Open the items to be collected"),
  m("Get a copy of a report or log under review"),
  m("Make the court package and certificate"),
  m("See the integrity alerts and holds"),
  m("See the turnaround and rejection figures"),
  m("See the users and their certificates"),
  m("Propose or confirm a change of a user, with a second person"),
  m("See the appointments of acting officers"),
  m("See the lists of cancelled certificates"),
  m("Bring in a list of cancelled certificates, with a second person"),
  m("See what each role may do"),
  m("See the health figures of the server"),
  m("See the state of the backups"),
  m("Open a case record on the main system"),
  m("Register or change a case record"),
  m("Approve a case, a review or a release"),
  m("Sign a step of a case"),
  m("Propose or confirm a change of a user"),
  m("Change a user, a role or a certificate alone"),
  m("Change or delete a record of the ledger"),
  m("Open your own activity log"),
  m("Change a user, or reset a sign-in"),
  m("Change the account of a Lab Manager"),
  m("Change the record of a Super Admin"),
  m("Appoint an acting Lab Manager"),
  m("Appoint an acting Team Lead"),
  m("Open or end a maintenance window"),
  m("Change the Auditor server's key"),
  m("Change the analyst of an item after receipt"),
  m("Correct what identifies a device"),
  m("Bring in a list of cancelled DSCs"),
];

/** Sentences with a changing part, by the names their blanks have in the Hindi text. */
const PATTERNS: [RegExp, string, string[]][] = [
  [/^the password must have at least (\d+) characters and at most (\d+) bytes$/, m("the password must have at least {min} characters and at most {max} bytes"), ["min", "max"]],
  [/^Work goes on, signatures missing\. Incidents open: (\d+)\. See Alerts\.$/, m("Work goes on, signatures missing. Incidents open: {n}. See Alerts."), ["n"]],
  [/^On hold since (.+) IST\. Incidents open: (\d+)\. See Alerts\.$/, m("On hold since {time} IST. Incidents open: {n}. See Alerts."), ["time", "n"]],
  [/^Re-sealed, seal no\. (.+)\. Collect it from the laboratory\.$/, m("Re-sealed, seal no. {seal}. Collect it from the laboratory."), ["seal"]],
  [/^The newest list of cancelled certificates of (.+) is more than 7 days old\. Bring in the new list\.$/, m("The newest list of cancelled certificates of {issuers} is more than 7 days old. Bring in the new list."), ["issuers"]],
  [/^Not checked: (\d+) of the (\d+) records of the case are newer than the last checkpoint\.$/, m("Not checked: {n} of the {total} records of the case are newer than the last checkpoint."), ["n", "total"]],
  [/^The device lock PIN or pattern of item (.+) that belongs to this form is not held any more: /, m("The device lock PIN or pattern of item {mark} that belongs to this form is not held any more: the draft was changed or removed, perhaps in another tab or window. Open that item, type the PIN or pattern again and save the item, then sign again."), ["mark"]],
];

/** A sentence of the server in the chosen language. */
export function serverSentence(sentence: string): string {
  const field = /^Check "(.+?)"(?: of item (.+?))?: it is missing or not in the expected form\. ?(.*)$/.exec(sentence);
  if (field) {
    const [, name, mark, rule] = field as unknown as [string, string, string | undefined, string];
    const check = mark
      ? t("Check \"{field}\" of item {mark}: it is missing or not in the expected form.", { field: t(name), mark })
      : t("Check \"{field}\": it is missing or not in the expected form.", { field: t(name) });
    return rule ? `${check} ${t(rule)}` : check;
  }
  // The condition of a re-sealed item; the damage is as the analyst typed it.
  const condition = /^Power: (.+?)\. Isolation: (.+?)\.(?: Damage: ([\s\S]*))?$/.exec(sentence);
  if (condition) {
    const [, power, isolation, damage] = condition as unknown as [string, string, string, string | undefined];
    const said = t("Power: {power}. Isolation: {isolation}.", { power: t(power), isolation: t(isolation) });
    return damage === undefined ? said : `${said} ${t("Damage: {text}", { text: damage })}`;
  }
  for (const [pattern, english, names] of PATTERNS) {
    const found = pattern.exec(sentence);
    if (found) return t(english, Object.fromEntries(names.map((name, i) => [name, found[i + 1]!])));
  }
  return t(sentence);
}
