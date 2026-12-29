// Help for each role (F5.11), in the words of docs/07-product/user-guide.md. Keep the two the same. It is part
// of the pages themselves: nothing is fetched.
import { t } from "./text";
import { useEffect, useRef, useState } from "react";
import type { Role } from "./api";
import PICTURES from "./help/pictures.json";
import { Icon } from "./icons";
import { reducedMotion } from "./motion";
import { ROLE_NAMES } from "./nav";
import type { Screen } from "./pages";
import { Note, PageHead } from "./ui";

/** One thing in a picture: the number of the step that speaks of it, its left edge and middle, and its width and
 * height, all in per cent of the picture. Older pictures have no height. */
type Mark = [step: number, x: number, y: number, width?: number, height?: number];
/** The pictures are taken by tools/demo-walk.js, which also writes where the marks stand. A picture that looks
 * different for each role is named with the role at its end, and is shown to that role only. */
const TAKEN = PICTURES as unknown as Record<string, { width: number; height: number; marks: Mark[] }>;
type Picture = string;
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

const REMINDERS: Topic = ["The bell", [
  "Select the bell at the top. It lists only what you can act on: records that wait for your signature, cases overdue or due within 7 days, broken seals, DSC certificates that end within 30 days, and changes of your own account.",
  "Nothing is sent to you. Look at the number beside the bell when you sign in.",
], ["bell"]];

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
      "Attach the request letter, seizure list and seal impression. Your computer's own window opens, and you choose the file there.",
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

const PLACES: Topic = ["Find your way", [
  "Press Ctrl K, or ⌘ K on a Mac, anywhere. Type a few letters of a page, a case or a Help topic, choose with the arrow keys and press Enter.",
  "The arrow at the left of a heading takes you back. The arrow to the right appears after that and takes you forward again.",
  "Settings, at the end of the menu, has the light or dark theme, less movement, and a new password or authenticator device.",
], ["palette", "settings"]];

const FILES = import.meta.glob<string>("./help/*.jpg", { eager: true, query: "?url", import: "default" });

const topicsOf = (role: Role): Topic[] =>
  [...HELP[role], ...(role === "super_admin" ? [] : [SIGNING]), REMINDERS, PLACES, ...EVERYONE];

/** The headings, for the search from anywhere. */
/** Each topic, then each of its steps. */
export const helpSteps = (role: Role) => topicsOf(role).flatMap(([title, steps]): [title: string, step?: string][] => [[title], ...steps.map((s): [string, string] => [title, s])]);

interface Shot { key: string; file: string; width: number; height: number; mark: Mark; title: string; step: string }

/** The pictures of a role in the order of its steps: each stands under the step that one of its marks speaks of. */
export function shotsOf(role: Role): Shot[] {
  return topicsOf(role).flatMap(([title, steps, pictures = []]) =>
    steps.flatMap((step, i) =>
      pictures.flatMap((name) => {
        const own = TAKEN[`${name}-${role}`] ? `${name}-${role}` : name;
        const mark = TAKEN[own]?.marks.find(([n]) => n === i + 1);
        return mark ? [{ key: `${title} ${i} ${own}`, file: own, ...TAKEN[own]!, mark, title, step }] : [];
      })));
}

/** The picture with an arrow at the thing the step names. The arrow comes from the side that has room. */
function Picture({ shot }: { shot: Shot }) {
  const [n, x, y, w = 14, h] = shot.mark;
  const fromRight = x < 12;
  return (
    <span className="shot">
      <img src={FILES[`./help/${shot.file}.jpg`]} width={shot.width} height={shot.height} alt={t("Picture of the page for {title}, step {numbers}", { title: t(shot.title), numbers: n })} loading="lazy" />
      {h && <i aria-hidden="true" style={{ left: `${x}%`, top: `${y - h / 2}%`, width: `${w}%`, height: `${h}%` }} />}
      <svg viewBox="0 0 64 28" aria-hidden="true" className={fromRight ? "points from-right" : "points"} style={{ left: `${fromRight ? Math.min(x + w, 92) : x}%`, top: `${y}%` }}>
        <path d="M2 10h36V2l24 12-24 12v-8H2z" />
      </svg>
    </span>
  );
}

/** One picture, large, with the ones before and after it. */
function Large({ shots, at, onAt }: { shots: Shot[]; at: number | null; onAt: (i: number | null) => void }) {
  const box = useRef<HTMLDialogElement>(null);
  const shot = at === null ? undefined : shots[at];
  const open = shot !== undefined;
  useEffect(() => {
    if (open) box.current?.showModal();
    else box.current?.close();
  }, [open]);
  const go = (by: number) => {
    if (at !== null && shots[at + by]) onAt(at + by);
  };
  return (
    <dialog ref={box} className="shot-large" aria-label={shot && t(shot.title)} onClose={() => onAt(null)}
      onClick={(ev) => ev.target === ev.currentTarget && onAt(null)}
      onKeyDown={(ev) => { if (ev.key === "ArrowRight") go(1); if (ev.key === "ArrowLeft") go(-1); }}>
      {shot && (
        <>
          <div className="shot-top">
            <strong>{t(shot.title)}</strong>
            <span className="muted" role="status">{t("Picture {n} of {total}", { n: at! + 1, total: shots.length })}</span>
            <button type="button" className="round" aria-label={t("Close")} onClick={() => onAt(null)}><Icon name="close" /></button>
          </div>
          <div className="shot-middle">
            <button type="button" className="round" aria-label={t("Previous picture")} disabled={at === 0} onClick={() => go(-1)}><Icon name="back" /></button>
            <div style={{ maxWidth: shot.width * 1.4 }}><Picture shot={shot} /></div>
            <button type="button" className="round" aria-label={t("Next picture")} disabled={at === shots.length - 1} onClick={() => go(1)}><Icon name="forward" /></button>
          </div>
          <p>{t(shot.step)}</p>
        </>
      )}
    </dialog>
  );
}

const idOf = (title: string) => `help-${title.toLowerCase().replace(/[^a-z]+/g, "-")}`;
const showTopic = (title: string) =>
  document.getElementById(idOf(title))?.scrollIntoView({ block: "start", behavior: reducedMotion() ? "auto" : "smooth" });

/** The headings at the side; the one that is being read is marked. */
function Topics({ titles }: { titles: string[] }) {
  const [read, setRead] = useState(titles[0]);
  useEffect(() => {
    const seen = new Set<string>();
    const watch = new IntersectionObserver((changes) => {
      for (const c of changes) c.isIntersecting ? seen.add(c.target.id) : seen.delete(c.target.id);
      const first = titles.find((title) => seen.has(idOf(title)));
      if (first) setRead(first);
    }, { rootMargin: "-100px 0px -45% 0px" });
    for (const title of titles) {
      const card = document.getElementById(idOf(title));
      if (card) watch.observe(card);
    }
    return () => watch.disconnect();
  }, [titles.join()]);
  return (
    <nav className="help-topics" aria-label={t("On this page")}>
      <h2>{t("On this page")}</h2>
      <ul>
        {titles.map((title) => (
          <li key={title}><button type="button" className={title === read ? "on" : undefined} aria-current={title === read ? "true" : undefined} onClick={() => showTopic(title)}>{t(title)}</button></li>
        ))}
      </ul>
    </nav>
  );
}

/** `topic`: the heading that the address names, from the search. */
export function HelpView({ role, topic }: { role: Role; topic?: string }) {
  const [at, setAt] = useState<number | null>(null);
  useEffect(() => {
    if (topic) showTopic(topic);
  }, [topic]);
  const topics = topicsOf(role);
  const shots = shotsOf(role);
  return (
    <>
      <PageHead title={t("Help")} />
      <div className="help">
        <div className="stack">
          <Note>{t("These are the steps of your role, {role}. Each picture stands under its step, and the arrow shows where to look. Select a picture to enlarge it.", { role: t(ROLE_NAMES[role]) })}</Note>
          {topics.map(([title, steps]) => (
            <section className="card" key={title} id={idOf(title)}>
              <h2>{t(title)}</h2>
              <ol className="topic">
                {steps.map((s, i) => (
                  <li key={s}>
                    <span>{t(s)}</span>
                    {shots.map((shot, k) => shot.title === title && shot.mark[0] === i + 1 && (
                      <button type="button" className="shot-open" key={shot.key} style={{ maxWidth: Math.min(shot.width, 760) }} onClick={() => setAt(k)} aria-label={t("Enlarge the picture of step {n}", { n: i + 1 })}><Picture shot={shot} /></button>
                    ))}
                  </li>
                ))}
              </ol>
            </section>
          ))}
        </div>
        <Topics titles={topics.map(([title]) => title)} />
      </div>
      <Large shots={shots} at={at} onAt={setAt} />
    </>
  );
}

export const HelpPage: Screen = ({ me, loc }) => <HelpView role={me.role} topic={loc.ref} />;
