// The reminders on an officer's first page (F5.16): what waits and what he or she can act on. The server works them
// out on every read. Nothing is shown when there is nothing to tell.
import { t, tx } from "./text";
import type { Reminders, ReminderStep } from "./api";
import { formatDate, formatDateTime } from "./format";
import { href, type PageId } from "./nav";
import { Status } from "./status";
import { Banner, Card, useLoad } from "./ui";
import { WaitingPanel } from "./waiting";

const STEPS: Record<ReminderStep, [words: string, page: PageId]> = {
  returned: ["Correct and send again", "my-cases"],
  accept: ["Accept or reject", "incoming"],
  assign: ["Assign an analyst", "assign"],
  receive: ["Receive your items", "receive"],
  examine: ["Examine your items", "examinations"],
  technical_review: ["Technical review", "technical-review"],
  final_review: ["Final review", "final-review"],
};

/** More certificates of other officers than this are folded into one line, so that they do not push the page down. */
const OPEN = 2;

function Certificate({ c, now }: { c: Reminders["certificates"][number]; now: Date }) {
  const ended = new Date(c.until) < now;
  return (
    <li className="row">
      <span className="grow">
        {c.own
          ? t(ended ? "Your DSC certificate ended on {date}" : "Your DSC certificate ends on {date}", { date: formatDateTime(c.until).slice(0, 11) })
          : t(ended ? "DSC certificate of {name} ended on {date}" : "DSC certificate of {name} ends on {date}", { name: c.name, date: formatDateTime(c.until).slice(0, 11) })}
        <span className="sub">{t("A new certificate is registered by two persons.")}</span>
      </span>
      <Status kind="waiting" label={ended ? t("Ended") : t("Ends soon")} />
    </li>
  );
}

export function RemindersView({ data, now }: { data: Reminders; now: Date }) {
  if (data.due.length + data.seals.length + data.certificates.length === 0) return null;
  const others = data.certificates.filter((c) => !c.own);
  const fold = others.length > OPEN;
  return (
    <Card title={t("Reminders")} note={t("Only what you can act on")}>
      <ul>
        {data.due.map((d) => {
          const [words, page] = STEPS[d.step];
          return (
            <li className="row" key={d.case_ref}>
              <span className="grow">
                {tx("Case {ref} · {words}", { ref: <span className="mono">{d.case_ref}</span>, words: t(words) })}
                <span className="sub">{t("Legal due date {date}", { date: formatDate(d.due_date) })}</span>
              </span>
              <Status kind="waiting" label={d.overdue ? t("Overdue") : t("Due soon")} />
              <a href={href(page, d.case_ref)}>{t("Open")}<span className="sr-only">{" "}{t("case {ref}", { ref: d.case_ref })}</span></a>
            </li>
          );
        })}
        {data.seals.map((s) => (
          <li className="row" key={`${s.case_ref} ${s.mark}`}>
            <span className="grow">
              {tx("Case {ref} · Item {mark} has a broken seal", { ref: <span className="mono">{s.case_ref}</span>, mark: s.mark })}
              <span className="sub">{t("{description}. Its work waits for your decision.", { description: s.description })}</span>
            </span>
            <a href={href("case-items", s.case_ref)}>{t("Open")}<span className="sr-only">{" "}{t("items of case {ref}", { ref: s.case_ref })}</span></a>
          </li>
        ))}
        {data.certificates.filter((c) => c.own || !fold).map((c) => <Certificate key={`${c.name} ${c.until}`} c={c} now={now} />)}
      </ul>
      {fold && (
        <details className="more fold">
          <summary>{t("DSC certificates of {n} officers have ended or end within 30 days", { n: others.length })}</summary>
          <ul>{others.map((c) => <Certificate key={`${c.name} ${c.until}`} c={c} now={now} />)}</ul>
        </details>
      )}
    </Card>
  );
}

export function RemindersPanel() {
  const [load, retry] = useLoad<Reminders>("/api/reminders");
  if (load.state === "loading") return null;
  if (load.state === "error") {
    return (
      <Banner icon="warning" title={t("The reminders could not be read")} right={<button type="button" className="btn" onClick={retry}>{t("Try again")}</button>}>
        {load.error.message}
      </Banner>
    );
  }
  return <RemindersView data={load.data} now={new Date()} />;
}

/** What a dashboard shows above its own cards: the reminders and the list of waiting signatures. */
export const HomePanels = () => <><RemindersPanel /><WaitingPanel /></>;
