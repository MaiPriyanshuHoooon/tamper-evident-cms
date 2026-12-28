// Help for each role (F5.11), in the words of docs/07-product/user-guide.md. Keep the two the same. It is part
// of the pages themselves: nothing is fetched.
import { t } from "./text";
import { useRef } from "react";
import type { Role } from "./api";
import PICTURES from "./help/pictures.json";
import { Icon } from "./icons";
import { ROLE_NAMES } from "./nav";
import type { Screen } from "./pages";
import { Card, Note, PageHead } from "./ui";

/** The pictures are taken by tools/demo-walk.js, which also writes where the numbers of the steps stand. */
type Picture = keyof typeof PICTURES;
type Topic = [title: string, steps: string[], pictures?: Picture[]];

const EVERYONE: Topic[] = [
  ["Sign in", [
    "Put your DSC token in the computer and start CMS Signing Program.",
    "On a Windows computer set up with the set-up program it starts by itself when you sign in to Windows. Keep its window open. If you closed it, sign out of Windows and in again.",
    "Type your user ID, password and the code of your authenticator device. Select Sign in.",
    "Type your DSC PIN only in the window titled CMS Signing Program. Never type it in a web page.",
    "If sign-in is refused, check each detail. After too many tries you are asked to wait.",
    "Take your token when you leave your desk. Removing it signs you out.",
  ], ["sign-in", "signer-unlock"]],
  ["Forgotten password or lost authenticator device", [
    "Lost one of the two: select Forgot password or lost phone? on the sign-in page. You need your own DSC token and the other one.",
    "Lost both: tell your Super Admin. A Super Admin tells the Lab Manager. Two other officers permit new ones.",
    "Then, within 24 hours, set them yourself on the sign-in page, with your own DSC token.",
    "If you did not ask for a reset that your pages report, tell the Auditor.",
  ], ["forgotten"]],
];

const REMINDERS: Topic = ["Reminders", [
  "The card Reminders on your first page lists only what you can act on: cases overdue or due within 7 days, broken seals and DSC certificates that end within 30 days.",
  "Nothing is sent to you. Look at your first page when you sign in.",
], ["reminders"]];

const SIGNING: Topic = ["Sign a record", [
  "Read every field in the signing program's window. Then select Sign there.",
  "While the program has not answered, the page is locked. To stop, select Cancel in the program.",
  "A record that needs more than one officer is saved only with the last signature, within 10 minutes of the start. Tell the next officer: the system sends no message.",
], ["signer-sign"]];

const RECEIPT: Topic = ["Print a receipt", [
  "After the Lab Manager has accepted a case, or after items were returned, open its Custody history and select Printed receipts.",
  "Choose the hand-over at the top, then select Print this receipt.",
  "The paper is not signed. To check one, open the same receipt in the system and compare the block code and the words.",
], ["custody", "printed-receipts"]];

const FIND: Topic = ["Find a case", [
  "Select Find cases in the menu. Type any part of a case number, FIR number, police station, item or officer's name. With several words, all must be found.",
  "Narrow the list with Status, On hold only or Overdue only, then select Search. With nothing typed, all your cases are listed.",
  "You find only the cases that you may open. Device lock PINs, comments and report text are not searched.",
], ["find-cases"]];

const HELP: Record<Role, Topic[]> = {
  io: [
    ["Register a case", [
      "Open New case. Fill in the case details and the legal details, with the due date and its reason.",
      "Attach the request letter, seizure list and seal impression. You pick each file in the signing program's window.",
      "Add each item: type, seal number, device details, condition, a photograph and a device lock if it has one.",
      "Select Next: review and sign, check everything and sign. Save draft keeps an unfinished case under My cases.",
    ], ["new-case", "new-item", "review-and-sign"]],
    ["Send a rejected case again", [
      "Open My cases, then Correct and send again. Read the reason at the top.",
      "Correct the case, the documents and the items. Attach each file again, or select Leave out. Sign.",
    ], ["my-cases"]],
    ["Receive the report and the items", [
      "On the Dashboard, under Reports ready, select Download. The signing program asks the Auditor server what was released, and saves the reports.",
      "If a report differs from the released one, do not use it. Tell the Auditor.",
      "When the laboratory returns items, check each new seal, type its number and sign. If a number differs, do not accept the item: tell the Lab Manager.",
    ], ["reports-ready", "return"]],
    RECEIPT,
    ["Correct a mistake after acceptance", [
      "Until the release, open My cases, then Correct a record. Choose what to correct, type the new value and the reason, and sign.",
      "The first record is never changed.",
    ], ["my-cases-correct"]],
    FIND,
  ],
  lab_manager: [
    ["Accept or reject a case", [
      "Open Incoming cases, then Accept or reject. Read the registration as it was signed.",
      "Answer the checks of seals, documents and items. Record the condition of every item, with a photograph.",
      "Choose the priority and sign. To reject, give the reason under Reject instead and sign.",
    ], ["acceptance", "acceptance-priority"]],
    RECEIPT,
    ["Monthly figures", [
      "Open Figures and choose a month. The charts show the same numbers as the tables.",
      "Select Print the monthly report to print the page of that month or to save it as a PDF. It is not signed.",
    ], ["figures"]],
    ["Final review", [
      "Open Final review, then Review. Get a copy of a report or log under Files if you need it.",
      "Release the report and sign, or return items with a reason for each and sign.",
      "You cannot do the final review if you did the technical review.",
    ], ["final-review"]],
    ["Court package", [
      "Open Court packages, type the case reference and select Open. It is made after release and not while the case is on hold.",
      "Select Export draft. The certificate in it is a draft: each person who signs completes it on paper.",
    ], ["court-package"]],
    ["Users, acting officers and cancelled certificates", [
      "A proposed change of a user waits under Waiting for your signature. Check the name, role and certificate fingerprint, then select Confirm and sign.",
      "A new list of cancelled certificates waits on Cancelled certificates. Check the authority, the number and the dates, then sign.",
    ], ["user-change"]],
    ["An integrity alert", [
      "Open Alerts. The case is on hold already.",
      "After the Auditor has written the incident record and signed, read it, tick that you agree and sign to release the hold.",
    ], ["manager-alerts"]],
    FIND,
  ],
  team_lead: [
    ["Assign an analyst", [
      "Open Assign analyst. Choose an analyst for each item, check the list and sign.",
    ], ["assignment"]],
    ["Change an analyst or name one for re-sealing", [
      "Open Team, then Change analyst. After receipt, the present analyst and the new analyst sign the same record.",
      "If the analyst is absent at re-seal, open Released cases to be re-sealed and name another, with a reason for each item.",
    ], ["team"]],
    ["Technical review", [
      "Open Technical review, then Review. Get a copy of each report and tool log under Files.",
      "Approve, or return items with a reason for each, and sign. You cannot review a report that you wrote.",
    ], ["technical-review"]],
    FIND,
  ],
  analyst: [
    ["Receive an item", [
      "Open the item from My queue. Type the seal number you see, say whether the seal is intact, and sign.",
      "If a seal number or a fingerprint differs, record the mismatch and sign. Wait for the Lab Manager.",
      "If the seal is broken but its number is right, choose Not intact, write what you see, attach photographs and sign. Then wait for the Lab Manager.",
    ], ["receive-item"]],
    ["Imaging and report", [
      "Open Examinations, then Open. Read the image, read it again after verification, and sign.",
      "Attach the report and the tool's own log as separate files, name the tool and its version, and sign.",
    ], ["imaging", "examination-report"]],
    ["Lock PIN and re-sealing", [
      "In My queue, select Reveal lock PIN · Sign on your own item. The reveal is recorded and the value is shown once, for 60 seconds.",
      "After release, give the new seal number, attach the impression of the seal, record the condition with a photograph, and sign.",
    ], ["queue", "re-sealing"]],
    FIND,
  ],
  auditor: [
    ["Read the checks, the ledger and the alerts", [
      "Sign in on the Auditor server, at its own address. It works when the main server is down.",
      "Integrity checks shows the last comparison and the last full check. Run check now asks for a full check.",
      "Alerts lists every alert. Open one to see the value in the Auditor's copy and the value found.",
      "Audit log lists every action and refused attempt. Nothing there can be changed.",
    ], ["checks", "alerts", "audit-log"]],
    ["Release a hold", [
      "First have the original put back, with the Lab Manager.",
      "Open the alert, select Open incident record, write the account, session, cause and how it was put back, and save.",
      "Tick that you have read the record and select Sign with DSC and release the hold. The Lab Manager signs after you.",
    ], ["alert", "incident"]],
    ["Maintenance window and clock", [
      "Before an update or a planned restore, open Maintenance, write the plan and sign. The Lab Manager signs before the start.",
      "From the 1st to the 7th, open Time comparison, write the time you read and its source, and sign.",
    ], ["maintenance", "time-comparison"]],
    ["Confirm a change of a user", [
      "A change of the Lab Manager's account or of a Super Admin's record is confirmed by you, on the main system: open Integrity checks there.",
    ]],
  ],
  super_admin: [
    ["Propose a change of a user", [
      "Open Users, then Propose a change. Fill in the name, role and account, attach the certificate file for a new user or certificate, and sign.",
      "Tell the Lab Manager. Nothing changes before the second signature.",
    ], ["propose-user"]],
    ["Acting officers", [
      "Open Acting officers, choose the officer who is away, the acting officer and the days, and sign. A second officer confirms.",
    ], ["acting"]],
    ["New list of cancelled certificates", [
      "Open Cancelled certificates, choose the list and the certificate of its authority, and sign.",
      "Tell a Lab Manager at once: the second signature is needed within 10 minutes.",
      "Ask the Auditor server's administrator to put the same list into the Auditor server's folder.",
    ], ["cancelled-certificates"]],
    ["What your account cannot do", [
      "You cannot open a case, or your own activity log. The attempt is refused and recorded.",
      "Roles shows what each role may and may never do.",
      "System health shows figures of the server: database, disk space, the Auditor server and the lists of cancelled certificates.",
      "Look at Backups every working day. If a run is missing or failed, tell the person who looks after the main server.",
    ], ["roles", "health", "backups"]],
  ],
};

const FILES = import.meta.glob<string>("./help/*.jpg", { eager: true, query: "?url", import: "default" });

/** A picture of the page, with the number of a step beside the thing it speaks of. It opens large when selected. */
function Shot({ name, title }: { name: Picture; title: string }) {
  const large = useRef<HTMLDialogElement>(null);
  const { width, height, marks } = PICTURES[name];
  const numbers = marks.map(([n]) => n).join(", ");
  const alt = t("Picture of the page for {title}, step {numbers}", { title, numbers });
  const picture = (
    <span className="shot">
      <img src={FILES[`./help/${name}.jpg`]} width={width} height={height} alt={alt} loading="lazy" />
      {marks.map(([n, x, y]) => <b key={n} aria-hidden="true" style={{ left: `${x}%`, top: `${y}%` }}>{n}</b>)}
    </span>
  );
  return (
    <>
      <button type="button" className="shot-open" onClick={() => large.current?.showModal()} aria-label={t("Enlarge: {alt}", { alt })}>{picture}</button>
      {/* A click beside the picture closes it, as Escape does. */}
      <dialog ref={large} className="shot-large" aria-label={title} onClick={() => large.current?.close()}>
        <button type="button" className="theme" aria-label={t("Close")}><Icon name="close" /></button>
        {picture}
      </dialog>
    </>
  );
}

export function HelpView({ role }: { role: Role }) {
  const topics = [...HELP[role], ...(role === "super_admin" ? [] : [SIGNING]), REMINDERS, ...EVERYONE];
  return (
    <>
      <PageHead trail={t("Support › Help")} title={t("Help")} />
      <Note>{t("These are the steps of your role, {role}. A number in a picture is the number of the step. Select a picture to enlarge it.", { role: t(ROLE_NAMES[role]) })}</Note>
      <div className="stack help">
        {topics.map(([title, steps, pictures = []]) => (
          <Card title={t(title)} key={title} reveal>
            <div className="topic">
              <ol>{steps.map((s) => <li key={s}>{t(s)}</li>)}</ol>
              {pictures.length > 0 && <div className="shots">{pictures.map((p) => <Shot key={p} name={p} title={t(title)} />)}</div>}
            </div>
          </Card>
        ))}
      </div>
    </>
  );
}

export const HelpPage: Screen = ({ me }) => <HelpView role={me.role} />;
