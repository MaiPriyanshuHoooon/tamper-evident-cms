// Help for each role (F5.11), in the words of docs/07-product/user-guide.md. Keep the two the same. It is part
// of the pages themselves: nothing is fetched.
import { m, t } from "./i18n";
import type { Role } from "./api";
import { ROLE_NAMES } from "./nav";
import type { Screen } from "./pages";
import { Card, Note, PageHead } from "./ui";

type Topic = [title: string, steps: string[]];

const EVERYONE: Topic[] = [
  [m("Sign in"), [
    m("Put your DSC token in the computer and start CMS Signing Program."),
    m("On a Windows computer set up with the set-up program it starts by itself when you sign in to Windows. Keep its window open. If you closed it, sign out of Windows and in again."),
    m("Type your user ID, password and the code of your authenticator device. Select Sign in."),
    m("Type your DSC PIN only in the window titled CMS Signing Program. Never type it in a web page."),
    m("If sign-in is refused, check each detail. After too many tries you are asked to wait."),
    m("Take your token when you leave your desk. Removing it signs you out."),
  ]],
  [m("Forgotten password or lost authenticator device"), [
    m("Lost one of the two: select Forgot password or lost phone? on the sign-in page. You need your own DSC token and the other one."),
    m("Lost both: tell your Super Admin. A Super Admin tells the Lab Manager. Two other officers permit new ones."),
    m("Then, within 24 hours, set them yourself on the sign-in page, with your own DSC token."),
    m("If you did not ask for a reset that your pages report, tell the Auditor."),
  ]],
];

const REMINDERS: Topic = [m("Reminders"), [
  m("The card Reminders on your first page lists only what you can act on: cases overdue or due within 7 days, broken seals and DSC certificates that end within 30 days."),
  m("Nothing is sent to you. Look at your first page when you sign in."),
]];

const SIGNING: Topic = [m("Sign a record"), [
  m("Read every field in the signing program's window. Then select Sign there."),
  m("While the program has not answered, the page is locked. To stop, select Cancel in the program."),
  m("A record that needs more than one officer is saved only with the last signature, within 10 minutes of the start. Tell the next officer: the system sends no message."),
]];

const LANGUAGE: Topic = [m("Language"), [
  m("Select English or हिन्दी at the top of the page, or on the sign-in page. The choice is kept in this browser only."),
  m("Records, signed text, file names and files do not change with the language. A record that was typed is shown as it was typed."),
]];

const RECEIPT: Topic = [m("Print a receipt"), [
  m("After the Lab Manager has accepted a case, or after items were returned, open its Custody history and select Printed receipts."),
  m("Choose the hand-over at the top, then select Print this receipt."),
  m("The paper is not signed. To check one, open the same receipt in the system and compare the block code and the words."),
]];

const FIND: Topic = [m("Find a case"), [
  m("Select Find cases in the menu. Type any part of a case number, FIR number, police station, item or officer's name. With several words, all must be found."),
  m("Narrow the list with Status, On hold only or Overdue only, then select Search. With nothing typed, all your cases are listed."),
  m("You find only the cases that you may open. Device lock PINs, comments and report text are not searched."),
]];

const HELP: Record<Role, Topic[]> = {
  io: [
    [m("Register a case"), [
      m("Open New case. Fill in the case details and the legal details, with the due date and its reason."),
      m("Attach the request letter, seizure list and seal impression. You pick each file in the signing program's window."),
      m("Add each item: type, seal number, device details, condition, a photograph and a device lock if it has one."),
      m("Select Next: review and sign, check everything and sign. Save draft keeps an unfinished case under My cases."),
    ]],
    [m("Send a rejected case again"), [
      m("Open My cases, then Correct and send again. Read the reason at the top."),
      m("Correct the case, the documents and the items. Attach each file again, or select Leave out. Sign."),
    ]],
    [m("Receive the report and the items"), [
      m("On the Dashboard, under Reports ready, select Download. The signing program asks the Auditor server what was released, and saves the reports."),
      m("If a report differs from the released one, do not use it. Tell the Auditor."),
      m("When the laboratory returns items, check each new seal, type its number and sign. If a number differs, do not accept the item: tell the Lab Manager."),
    ]],
    RECEIPT,
    [m("Correct a mistake after acceptance"), [
      m("Until the release, open My cases, then Correct a record. Choose what to correct, type the new value and the reason, and sign."),
      m("The first record is never changed."),
    ]],
    FIND,
  ],
  lab_manager: [
    [m("Accept or reject a case"), [
      m("Open Incoming cases, then Accept or reject. Read the registration as it was signed."),
      m("Answer the checks of seals, documents and items. Record the condition of every item, with a photograph."),
      m("Choose the priority and sign. To reject, give the reason under Reject instead and sign."),
    ]],
    RECEIPT,
    [m("Monthly figures"), [
      m("Open Figures and choose a month. The charts show the same numbers as the tables."),
      m("Select Print the monthly report to print the page of that month or to save it as a PDF. It is not signed."),
    ]],
    [m("Final review"), [
      m("Open Final review, then Review. Get a copy of a report or log under Files if you need it."),
      m("Release the report and sign, or return items with a reason for each and sign."),
      m("You cannot do the final review if you did the technical review."),
    ]],
    [m("Court package"), [
      m("Open Court packages, type the case reference and select Open. It is made after release and not while the case is on hold."),
      m("Select Export draft. The certificate in it is a draft: each person who signs completes it on paper."),
    ]],
    [m("Users, acting officers and cancelled certificates"), [
      m("A proposed change of a user waits under Waiting for your signature. Check the name, role and certificate fingerprint, then select Confirm and sign."),
      m("A new list of cancelled certificates waits on Cancelled certificates. Check the authority, the number and the dates, then sign."),
    ]],
    [m("An integrity alert"), [
      m("Open Alerts. The case is on hold already."),
      m("After the Auditor has written the incident record and signed, read it, tick that you agree and sign to release the hold."),
    ]],
    FIND,
  ],
  team_lead: [
    [m("Assign an analyst"), [
      m("Open Assign analyst. Choose an analyst for each item, check the list and sign."),
    ]],
    [m("Change an analyst or name one for re-sealing"), [
      m("Open Team, then Change analyst. After receipt, the present analyst and the new analyst sign the same record."),
      m("If the analyst is absent at re-seal, open Released cases to be re-sealed and name another, with a reason for each item."),
    ]],
    [m("Technical review"), [
      m("Open Technical review, then Review. Get a copy of each report and tool log under Files."),
      m("Approve, or return items with a reason for each, and sign. You cannot review a report that you wrote."),
    ]],
    FIND,
  ],
  analyst: [
    [m("Receive an item"), [
      m("Open the item from My queue. Type the seal number you see, say whether the seal is intact, and sign."),
      m("If a seal number or a fingerprint differs, record the mismatch and sign. Wait for the Lab Manager."),
      m("If the seal is broken but its number is right, choose Not intact, write what you see, attach photographs and sign. Then wait for the Lab Manager."),
    ]],
    [m("Imaging and report"), [
      m("Open Examinations, then Open. Read the image, read it again after verification, and sign."),
      m("Attach the report and the tool's own log as separate files, name the tool and its version, and sign."),
    ]],
    [m("Lock PIN and re-sealing"), [
      m("In My queue, select Reveal lock PIN · Sign on your own item. The reveal is recorded and the value is shown once, for 60 seconds."),
      m("After release, give the new seal number, attach the impression of the seal, record the condition with a photograph, and sign."),
    ]],
    FIND,
  ],
  auditor: [
    [m("Read the checks, the ledger and the alerts"), [
      m("Sign in on the Auditor server, at its own address. It works when the main server is down."),
      m("Integrity checks shows the last comparison and the last full check. Run check now asks for a full check."),
      m("Alerts lists every alert. Open one to see the value in the Auditor's copy and the value found."),
      m("Audit log lists every action and refused attempt. Nothing there can be changed."),
    ]],
    [m("Release a hold"), [
      m("First have the original put back, with the Lab Manager."),
      m("Open the alert, select Open incident record, write the account, session, cause and how it was put back, and save."),
      m("Tick that you have read the record and select Sign with DSC and release the hold. The Lab Manager signs after you."),
    ]],
    [m("Maintenance window and clock"), [
      m("Before an update or a planned restore, open Maintenance, write the plan and sign. The Lab Manager signs before the start."),
      m("From the 1st to the 7th, open Time comparison, write the time you read and its source, and sign."),
    ]],
    [m("Confirm a change of a user"), [
      m("A change of the Lab Manager's account or of a Super Admin's record is confirmed by you, on the main system: open Integrity checks there."),
    ]],
  ],
  super_admin: [
    [m("Propose a change of a user"), [
      m("Open Users, then Propose a change. Fill in the name, role and account, attach the certificate file for a new user or certificate, and sign."),
      m("Tell the Lab Manager. Nothing changes before the second signature."),
    ]],
    [m("Acting officers"), [
      m("Open Acting officers, choose the officer who is away, the acting officer and the days, and sign. A second officer confirms."),
    ]],
    [m("New list of cancelled certificates"), [
      m("Open Cancelled certificates, choose the list and the certificate of its authority, and sign."),
      m("Tell a Lab Manager at once: the second signature is needed within 10 minutes."),
      m("Ask the Auditor server's administrator to put the same list into the Auditor server's folder."),
    ]],
    [m("What your account cannot do"), [
      m("You cannot open a case, or your own activity log. The attempt is refused and recorded."),
      m("Roles shows what each role may and may never do."),
      m("System health shows figures of the server: database, disk space, the Auditor server and the lists of cancelled certificates."),
      m("Look at Backups every working day. If a run is missing or failed, tell the person who looks after the main server."),
    ]],
  ],
};

export function HelpView({ role }: { role: Role }) {
  const topics = [...HELP[role], ...(role === "super_admin" ? [] : [SIGNING]), REMINDERS, ...EVERYONE, LANGUAGE];
  return (
    <>
      <PageHead trail={t("Support › Help")} title={t("Help")} />
      <Note>{t("These are the steps of your role, {role}.", { role: t(ROLE_NAMES[role]) })}</Note>
      <div className="stack help">
        {topics.map(([title, steps]) => (
          <Card title={t(title)} key={title} reveal>
            <ol>{steps.map((s) => <li key={s}>{t(s)}</li>)}</ol>
          </Card>
        ))}
      </div>
    </>
  );
}

export const HelpPage: Screen = ({ me }) => <HelpView role={me.role} />;
