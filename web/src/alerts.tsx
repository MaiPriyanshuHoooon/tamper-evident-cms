import { m, t } from "./i18n";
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
  /** The same in the differences of an incident, as they are signed. */
  ledger_block?: number;
}

/** Each kind of alert in words of its own (server/internal/auditor). */
const KINDS: Record<string, string> = {
  mismatch: m("Ledger mismatch"),
  no_comparison: m("Records could not be compared"),
  no_full_check: m("The full check has not finished for three hours"),
  command: m("Database command from outside the application"),
  log: m("Database command log is not complete"),
  case_check: m("A case failed its check"),
  late: m("A record arrived late"),
  audit_log: m("Audit log does not agree"),
  clock: m("A server clock is wrong"),
  file: m("Evidence file changed, missing or unreadable"),
  held_block: m("A record was saved on a held case"),
  refused: m("A record was refused"),
  restored: m("Auditor server restored from a backup"),
  report_mismatch: m("A report that reached an officer differs"),
  receipt_overdue: m("A record waited too long for its receipt"),
  files_overdue: m("The stored files have not been checked"),
  auditor_changed: m("The record of an Auditor was changed"),
  certificate_and_reset: m("A new certificate and a reset or change of sign-in within 7 days"),
  second_setup: m("A password was set up again without a reset"),
};

export const alertTitle = (kind: string, say = t) => say(KINDS[kind] ?? m("Alert"));

/** An alert or a hold that names no case covers the whole ledger (FR-AUD-13). */
export const caseName = (ref: string, say = t) => (ref === "" ? say(m("Whole ledger")) : ref);

const TABLES: Record<string, string> = {
  items: m("Item"), cases: m("Case"), files: m("Evidence file"), second_files: m("Second copy of a file"),
  ledger_blocks: m("Ledger block"), auditor_copy: m("Auditor's copy"), audit_log: m("Audit log"), alerts: m("Alerts"), receipts: m("Receipt"),
};
const FIELDS: Record<string, string> = {
  seal_no: m("seal number"), new_seal_no: m("new seal number"), serial_no: m("serial number"),
  withdrawn_later: m("withdrawn by a later list"), unworkable: m("cannot be worked out"),
  contents: m("contents"), protection: m("add-only protection"), record: m("record"), changed: m("changed"), added: m("added"), missing: m("missing") };
const plainWords = (s: string) => (Object.hasOwn(FIELDS, s) ? t(FIELDS[s]!) : s.replaceAll("_", " "));
/** A stored file is one thing with no fields: what differs is its contents. */
const fieldName = (d: Difference) => d.field || (d.table === "files" || d.table === "second_files" ? "contents" : "record");

export function DifferenceTable({ differences }: { differences: Difference[] }) {
  if (differences.length === 0) return <p className="empty">{t("No record that differs is named.")}</p>;
  // A report that differed is what an officer received, not what the main server's tables hold.
  const report = differences.every((d) => d.field === "report");
  return (
    <div className="table-scroll" tabIndex={0} role="region" aria-label={t("Records that differ")}>
      <table className="differences">
        <thead>
          <tr>
            <th scope="col">{t("Record")}</th>
            <th scope="col">{t("Field")}</th>
            <th scope="col">{t("Ledger (Auditor's copy)")}</th>
            <th scope="col">{report ? t("Received by the officer") : t("On the main server")}</th>
          </tr>
        </thead>
        <tbody>
          {differences.map((d, i) => (
            <tr className="alert-row" key={i}>
              <td>
                {d.field === "report" ? t("Report of item") : Object.hasOwn(TABLES, d.table) ? t(TABLES[d.table]!) : plainWords(d.table)}
                {d.key && <span className="sub mono">{d.key}</span>}
                <span className="sub">
                  {[d.case && t("Case {ref}", { ref: d.case }), (d.block || d.ledger_block) ? t("Block {n}", { n: (d.block || d.ledger_block)! }) : ""].filter(Boolean).join(" · ")}
                </span>
              </td>
              <td>{plainWords(fieldName(d))}<span className="sub">{plainWords(d.what)}</span></td>
              <td className="mono">{d.right || "–"}</td>
              <td className="mono"><strong>{d.found || "–"}</strong></td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
