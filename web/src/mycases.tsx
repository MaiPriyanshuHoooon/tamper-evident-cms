// The IO's own cases (F5.3): open a saved draft again, correct and send again a
// returned case, and correct a record. No mockup exists: a plain page from the
// existing cards.
import { m, t } from "./i18n";
import { useState } from "react";
import { deleteDraft, type IoDashboard, type Me } from "./api";
import { Correction, correctable, CorrectionsCard } from "./correct";
import { dueColumn, HeldBanner, NothingHere } from "./forms";
import { formatDateTime } from "./format";
import { NewCaseScreen } from "./intake";
import { href } from "./nav";
import { fromDraft, fromRecord, type Draft } from "./reopen";
import { useRecord } from "./record";
import { caseStatus, Status } from "./status";
import { Card, Loaded, PageHead, Table, useLoad } from "./ui";

export interface DraftRow {
  id: string;
  case_ref: string;
  saved_at: string;
}
type Row = Pick<IoDashboard["cases"][number], "case_ref" | "title" | "status" | "on_hold" | "due_date" | "overdue">;

const AFTER_ACCEPTANCE = ["accepted", "assigned", "in_examination", "tech_review", "final_review"];
const nextStep = (c: Row) =>
  c.on_hold ? null : c.status === "rejected" ? m("Correct and send again") : AFTER_ACCEPTANCE.includes(c.status) ? m("Correct a record") : null;

/** Asks first. True when the draft was removed. */
export async function askAndDelete(d: DraftRow, ask: (question: string) => boolean): Promise<boolean> {
  if (!ask(t("Delete the saved draft of case {ref}, saved {time}? What was typed, and any device lock PIN or pattern held with it, cannot be brought back.", { ref: d.case_ref || t("with no reference"), time: formatDateTime(d.saved_at) }))) return false;
  await deleteDraft(d.id);
  return true;
}

function DeleteDraft({ draft, onDeleted }: { draft: DraftRow; onDeleted: () => void }) {
  const [problem, setProblem] = useState("");
  const [busy, setBusy] = useState(false);
  const run = () => {
    setBusy(true);
    setProblem("");
    askAndDelete(draft, (q) => window.confirm(q))
      .then((done) => (done ? onDeleted() : setBusy(false)))
      .catch((e: unknown) => {
        setProblem(e instanceof Error ? e.message : String(e));
        setBusy(false);
      });
  };
  return (
    <>
      <button type="button" className="btn" disabled={busy} onClick={run}>{t("Delete")}<span className="sr-only">{" "}{t("draft {ref}", { ref: draft.case_ref })}</span></button>
      {problem && <span role="alert"> {problem}</span>}
    </>
  );
}

export function MyCasesView({ cases, drafts, onDeleted = () => {} }: { cases: Row[]; drafts: DraftRow[]; onDeleted?: () => void }) {
  // A draft of a returned case holds what is being sent again: that case is opened from its own row.
  const returned = new Set(cases.filter((c) => c.status === "rejected").map((c) => c.case_ref));
  return (
    <>
      <PageHead trail={t("Home › My cases")} title={t("My cases")} />
      <div className="stack">
        <Card title={t("Saved drafts")} note={t("Not signed, so not yet part of the record")}>
          <Table
            label={t("Saved drafts")}
            empty={t("You have no saved draft.")}
            rows={drafts.filter((d) => !returned.has(d.case_ref))}
            rowKey={(d) => d.id}
            columns={[
              { head: t("Case reference"), cell: (d) => <span className="mono">{d.case_ref || t("Not entered")}</span> },
              { head: t("Saved (IST)"), cell: (d) => formatDateTime(d.saved_at) },
              { head: t("Open"), cell: (d) => <a href={href("new-case", d.id)}>{t("Open draft")}<span className="sr-only"> {d.case_ref}</span></a> },
              { head: t("Delete"), cell: (d) => <DeleteDraft draft={d} onDeleted={onDeleted} /> },
            ]}
          />
        </Card>
        <Card title={t("My cases")}>
          <Table
            label={t("My cases")}
            empty={t("You have no cases.")}
            rows={cases}
            rowKey={(c) => c.case_ref}
            alert={(c) => c.on_hold}
            columns={[
              { head: t("Case"), cell: (c) => <a className="mono" href={href("custody", c.case_ref)}>{c.case_ref}</a> },
              { head: t("Title"), cell: (c) => <strong>{c.title}</strong> },
              dueColumn<Row>(),
              { head: t("Status"), cell: (c) => <Status {...caseStatus(c.status, c.on_hold)} /> },
              {
                head: t("Next step"),
                cell: (c) => {
                  const step = nextStep(c);
                  return step ? <a href={href("my-cases", c.case_ref)}>{t(step)}<span className="sr-only"> {c.case_ref}</span></a> : "—";
                },
              },
            ]}
          />
        </Card>
      </div>
    </>
  );
}

function List() {
  const [cases, retryCases] = useLoad<IoDashboard>("/api/dashboard");
  const [drafts, retryDrafts] = useLoad<{ drafts: DraftRow[] }>("/api/drafts");
  return (
    <Loaded load={cases} retry={retryCases}>
      {(c) => <Loaded load={drafts} retry={retryDrafts}>{(d) => <MyCasesView cases={c.cases} drafts={d.drafts} onDeleted={retryDrafts} />}</Loaded>}
    </Loaded>
  );
}

export function DraftScreen({ me, id }: { me: Me; id: string }) {
  const [load, retry] = useLoad<Draft>(`/api/drafts/${encodeURIComponent(id)}`);
  return <Loaded load={load} retry={retry}>{(d) => <NewCaseScreen me={me} start={fromDraft(d)} />}</Loaded>;
}

/** A returned case starts from the draft saved for it, if one is, and otherwise from what was signed. */
function Resend({ me, record }: { me: Me; record: Parameters<typeof fromRecord>[0] }) {
  const [load, retry] = useLoad<{ drafts: DraftRow[] }>("/api/drafts");
  return (
    <Loaded load={load} retry={retry}>
      {({ drafts }) => {
        const saved = drafts.find((d) => d.case_ref === record.case_ref);
        return saved ? <ResendDraft me={me} id={saved.id} record={record} /> : <NewCaseScreen me={me} start={fromRecord(record)} />;
      }}
    </Loaded>
  );
}

function ResendDraft({ me, id, record }: { me: Me; id: string; record: Parameters<typeof fromRecord>[0] }) {
  const [load, retry] = useLoad<Draft>(`/api/drafts/${encodeURIComponent(id)}`);
  return (
    <Loaded load={load} retry={retry}>
      {(d) => {
        const signed = fromRecord(record);
        const saved = fromDraft(d);
        return (
          <NewCaseScreen me={me} start={{
            ...saved,
            action: signed.action,
            returned: signed.returned,
            // What was signed before stays listed until it is attached or left out, also after a draft is saved.
            again: [...saved.again, ...signed.again.filter((f) => !saved.again.some((o) => o.sha256 === f.sha256))],
            locksToType: signed.locksToType.filter((mark) => !d.locked.includes(mark)),
          }} />
        );
      }}
    </Loaded>
  );
}

function One({ me, caseRef }: { me: Me; caseRef: string }) {
  const [load, retry] = useRecord(caseRef);
  return (
    <Loaded load={load} retry={retry}>
      {(d) => {
        if (d.on_hold) return <><PageHead trail={t("My cases")} title={t("Case {ref}", { ref: d.case_ref })} /><HeldBanner /></>;
        if (d.status === "rejected") return <Resend me={me} record={d} />;
        if (correctable(d) && d.registration.mine) {
          return (
            <>
              <PageHead trail={t("My cases › {ref}", { ref: d.case_ref })} title={t("Correct a record · Case {ref}", { ref: d.case_ref })}><span>{d.title}</span></PageHead>
              <Correction data={d} which="registration" />
              <CorrectionsCard data={d} />
            </>
          );
        }
        return <NothingHere title={t("Case {ref}", { ref: d.case_ref })}>{t("There is nothing you can correct or send again in this case now.")}</NothingHere>;
      }}
    </Loaded>
  );
}

export const MyCasesScreen = ({ me, caseRef }: { me: Me; caseRef: string }) => (caseRef ? <One key={caseRef} me={me} caseRef={caseRef} /> : <List />);
