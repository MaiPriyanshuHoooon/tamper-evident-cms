// The IO's own cases (F5.3): open a saved draft again, correct and send again a
// returned case, and correct a record. No mockup exists: a plain page from the
// existing cards.
import type { IoDashboard, Me } from "./api";
import { Correction, correctable } from "./correct";
import { HeldBanner, NothingHere } from "./forms";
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
type Row = Pick<IoDashboard["cases"][number], "case_ref" | "title" | "status" | "on_hold">;

const AFTER_ACCEPTANCE = ["accepted", "assigned", "in_examination", "tech_review", "final_review"];
const nextStep = (c: Row) =>
  c.on_hold ? null : c.status === "rejected" ? "Correct and send again" : AFTER_ACCEPTANCE.includes(c.status) ? "Correct a record" : null;

export function MyCasesView({ cases, drafts }: { cases: Row[]; drafts: DraftRow[] }) {
  // A draft of a returned case holds what is being sent again: that case is opened from its own row.
  const returned = new Set(cases.filter((c) => c.status === "rejected").map((c) => c.case_ref));
  return (
    <>
      <PageHead trail="Home › My cases" title="My cases" />
      <div className="stack">
        <Card title="Saved drafts" note="Not signed, so not yet part of the record">
          <Table
            label="Saved drafts"
            empty="You have no saved draft."
            rows={drafts.filter((d) => !returned.has(d.case_ref))}
            rowKey={(d) => d.id}
            columns={[
              { head: "Case reference", cell: (d) => <span className="mono">{d.case_ref || "Not entered"}</span> },
              { head: "Saved (IST)", cell: (d) => formatDateTime(d.saved_at) },
              { head: "Open", cell: (d) => <a href={href("new-case", d.id)}>Open draft<span className="sr-only"> {d.case_ref}</span></a> },
            ]}
          />
        </Card>
        <Card title="My cases">
          <Table
            label="My cases"
            empty="You have no cases."
            rows={cases}
            rowKey={(c) => c.case_ref}
            alert={(c) => c.on_hold}
            columns={[
              { head: "Case", cell: (c) => <a className="mono" href={href("custody", c.case_ref)}>{c.case_ref}</a> },
              { head: "Title", cell: (c) => <strong>{c.title}</strong> },
              { head: "Status", cell: (c) => <Status {...caseStatus(c.status, c.on_hold)} /> },
              {
                head: "Next step",
                cell: (c) => {
                  const step = nextStep(c);
                  return step ? <a href={href("my-cases", c.case_ref)}>{step}<span className="sr-only"> {c.case_ref}</span></a> : "—";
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
      {(c) => <Loaded load={drafts} retry={retryDrafts}>{(d) => <MyCasesView cases={c.cases} drafts={d.drafts} />}</Loaded>}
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
        if (d.on_hold) return <><PageHead trail="My cases" title={`Case ${d.case_ref}`} /><HeldBanner /></>;
        if (d.status === "rejected") return <Resend me={me} record={d} />;
        if (correctable(d) && d.registration.mine) {
          return (
            <>
              <PageHead trail={`My cases › ${d.case_ref}`} title={`Correct a record · Case ${d.case_ref}`}><span>{d.title}</span></PageHead>
              <Correction data={d} which="registration" />
            </>
          );
        }
        return <NothingHere title={`Case ${d.case_ref}`}>There is nothing you can correct or send again in this case now.</NothingHere>;
      }}
    </Loaded>
  );
}

export const MyCasesScreen = ({ me, caseRef }: { me: Me; caseRef: string }) => (caseRef ? <One key={caseRef} me={me} caseRef={caseRef} /> : <List />);
