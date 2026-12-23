// What an alert is and what differs, in the words both the Auditor's pages and
// the Lab Manager's page use (FR-ALR-01).

export interface Difference {
  table: string;
  case: string;
  key: string;
  field: string;
  what: string;
  right: string;
  found: string;
  block?: number;
}

/** Each kind of alert in words of its own (server/internal/auditor). */
const KINDS: Record<string, string> = {
  mismatch: "Ledger mismatch",
  no_comparison: "Records could not be compared",
  command: "Database command from outside the application",
  log: "Database command log is not complete",
  case_check: "A case failed its check",
  late: "A record arrived late",
  audit_log: "Audit log does not agree",
  clock: "A server clock is wrong",
  file: "Evidence file changed, missing or unreadable",
  held_block: "A record was saved on a held case",
  refused: "A record was refused",
  restored: "Auditor server restored from a backup",
};

export const alertTitle = (kind: string) => KINDS[kind] ?? "Alert";

/** An alert or a hold that names no case covers the whole ledger (FR-AUD-13). */
export const caseName = (ref: string) => (ref === "" ? "Whole ledger" : ref);

const TABLES: Record<string, string> = {
  items: "Item", cases: "Case", files: "Evidence file", second_files: "Second copy of a file",
  ledger_blocks: "Ledger block", auditor_copy: "Auditor's copy", audit_log: "Audit log", receipts: "Receipt",
};
const plainWords = (s: string) => s.replaceAll("_", " ");

export function DifferenceTable({ differences }: { differences: Difference[] }) {
  if (differences.length === 0) return <p className="empty">No record that differs is named.</p>;
  return (
    <div className="table-scroll" tabIndex={0} role="region" aria-label="Records that differ">
      <table className="differences">
        <thead>
          <tr>
            <th scope="col">Record</th>
            <th scope="col">Field</th>
            <th scope="col">Ledger (Auditor's copy)</th>
            <th scope="col">On the main server</th>
          </tr>
        </thead>
        <tbody>
          {differences.map((d, i) => (
            <tr className="alert-row" key={i}>
              <td>
                {TABLES[d.table] ?? plainWords(d.table)}
                {d.key && <span className="sub mono">{d.key}</span>}
                <span className="sub">
                  {[d.case && `Case ${d.case}`, d.block ? `Block ${d.block}` : ""].filter(Boolean).join(" · ")}
                </span>
              </td>
              <td>{plainWords(d.field || "record")}<span className="sub">{plainWords(d.what)}</span></td>
              <td className="mono">{d.right || "–"}</td>
              <td className="mono"><strong>{d.found || "–"}</strong></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
