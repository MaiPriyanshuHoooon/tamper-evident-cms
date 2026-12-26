// The reminders on an officer's first page (F5.16): what waits and what he or she can act on. The server works them
// out on every read. Nothing is shown when there is nothing to tell.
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

export function RemindersView({ data, now }: { data: Reminders; now: Date }) {
  if (data.due.length + data.seals.length + data.certificates.length === 0) return null;
  return (
    <Card title="Reminders" note="Only what you can act on">
      <ul>
        {data.due.map((d) => {
          const [words, page] = STEPS[d.step];
          return (
            <li className="row" key={d.case_ref}>
              <span className="grow">
                Case <span className="mono">{d.case_ref}</span> · {words}
                <span className="sub">Legal due date {formatDate(d.due_date)}</span>
              </span>
              <Status kind={d.overdue ? "mismatch" : "waiting"} label={d.overdue ? "Overdue" : "Due soon"} />
              <a href={href(page, d.case_ref)}>Open<span className="sr-only"> case {d.case_ref}</span></a>
            </li>
          );
        })}
        {data.seals.map((s) => (
          <li className="row" key={`${s.case_ref} ${s.mark}`}>
            <span className="grow">
              Case <span className="mono">{s.case_ref}</span> · Item {s.mark} has a broken seal
              <span className="sub">{s.description}. Its work waits for your decision.</span>
            </span>
            <a href={href("case-items", s.case_ref)}>Open<span className="sr-only"> items of case {s.case_ref}</span></a>
          </li>
        ))}
        {data.certificates.map((c) => {
          const ended = new Date(c.until) < now;
          return (
            <li className="row" key={`${c.name} ${c.until}`}>
              <span className="grow">
                {c.own ? "Your DSC certificate" : `DSC certificate of ${c.name}`} {ended ? "ended" : "ends"} on {formatDateTime(c.until).slice(0, 11)}
                <span className="sub">A new certificate is registered by two persons.</span>
              </span>
              <Status kind={ended ? "mismatch" : "waiting"} label={ended ? "Ended" : "Ends soon"} />
            </li>
          );
        })}
      </ul>
    </Card>
  );
}

export function RemindersPanel() {
  const [load, retry] = useLoad<Reminders>("/api/reminders");
  if (load.state === "loading") return null;
  if (load.state === "error") {
    return (
      <Banner icon="warning" title="The reminders could not be read" right={<button type="button" className="btn" onClick={retry}>Try again</button>}>
        {load.error.message}
      </Banner>
    );
  }
  return <RemindersView data={load.data} now={new Date()} />;
}

/** What a dashboard shows above its own cards: the reminders and the list of waiting signatures. */
export const HomePanels = () => <><RemindersPanel /><WaitingPanel /></>;
