// Court packages (ui-spec, mockup court-package.png): the export of one released case and the print of its
// certificate. Both are plain links to the server, which makes every check again and answers a refusal in its own
// words. The page claims no result of a check: it has not run one.
import { HeldBanner } from "./forms";
import { Icon } from "./icons";
import { useRecord, type CaseRecord } from "./record";
import { Status } from "./status";
import { FindCase } from "./timeline";
import { Banner, Card, Loaded, Note, PageHead, Table } from "./ui";

// The states of a case whose reports are released (server/internal/workflow: report.downloaded).
const RELEASED = ["released", "resealed", "closed", "erased"];

type Signature = { part: string; by: string };

/** Who has to sign the certificate, as it is laid out in certificate.txt. */
function signatures(r: CaseRecord, old: boolean): Signature[] {
  const items = r.items.filter((i) => i.status !== "removed");
  const system = "this system's own records";
  if (old) {
    return [
      ...items.map((i) => ({ part: `Certificate, item ${i.mark}`, by: "Who signs is to be settled with the law officer" })),
      { part: `Certificate, ${system}`, by: "Lab Manager" },
    ];
  }
  return [
    ...items.flatMap((i) => [
      { part: `Part A, item ${i.mark}`, by: "The party: the person in charge of the device or of the source" },
      { part: `Part B, item ${i.mark}`, by: i.report ? `The expert: ${i.report.by}` : "The expert" },
    ]),
    { part: `Part A, ${system}`, by: "Lab Manager" },
    { part: `Part B, ${system}`, by: "The expert" },
  ];
}

const contents = (certificate: string) => [
  { document: "Released reports", check: "Each stored file is read again and its fingerprint compared" },
  { document: "Custody timeline", check: "Written from the ledger blocks of the case" },
  { document: "Case blocks, case root and proofs", check: "Numbered, with the count signed by the Auditor" },
  { document: "Auditor's signed checkpoint", check: "Must cover every block in the package" },
  { document: "File fingerprints", check: "SHA-256, listed from the signed blocks" },
  { document: certificate, check: "Filled in from the case record; the signatures are added on paper" },
  { document: "Incidents of this case", check: "Every incident and hold on record is printed" },
];

export function CourtPackageView({ record }: { record: CaseRecord }) {
  const ref = record.case_ref;
  const query = `?case=${encodeURIComponent(ref)}`;
  const old = record.registration.data.case.pending_before_2024_07_01 === true;
  const certificate = old ? "Section 65B certificate" : "Section 63 certificate, Part A and Part B";
  // A reopened case keeps its released reports until the amended ones are released.
  const released = RELEASED.includes(record.status) || record.reopened !== undefined;
  const offered = released && !record.on_hold;
  return (
    <>
      <PageHead trail={`Court packages › ${ref}`} title={`Court package · Case ${ref}`}>
        {offered && (
          <a className="btn primary" href={`/api/cases/court-package${query}`}>
            <Icon name="file" size={16} />
            Export draft
          </a>
        )}
      </PageHead>
      {record.on_hold && <HeldBanner />}
      {!released && !record.on_hold && (
        <Banner icon="clock" title="No court package yet">A court package is made after the reports of the case are released.</Banner>
      )}
      <div className="columns">
        <Card title="Contents" note="Checked again at every export">
          <Table
            label="Contents"
            empty="Nothing."
            rows={contents(certificate)}
            rowKey={(c) => c.document}
            columns={[
              { head: "Document", cell: (c) => <strong>{c.document}</strong> },
              { head: "Check at export", cell: (c) => c.check },
            ]}
          />
          <Note>The check program, cms-verify, is not inside the ZIP file. The court or the defence gets it separately.</Note>
        </Card>
        <div className="stack">
          <Card title="Law that applies">
            <dl className="pairs">
              <dt>Law</dt>
              <dd><strong>{old ? "Section 65B, Indian Evidence Act, 1872" : "BSA Section 63"}</strong></dd>
            </dl>
            <Note>As recorded at registration, confirmed by the Lab Manager.</Note>
          </Card>
          <Card title="Signatures needed">
            <ul>
              {signatures(record, old).map((s) => (
                <li className="row" key={s.part}>
                  <span className="grow">
                    {s.part}
                    <span className="sub">{s.by}</span>
                  </span>
                  <Status kind="waiting" label="Awaiting" />
                </li>
              ))}
            </ul>
          </Card>
          <Card title="How the record is described">
            <dl className="pairs">
              <dt>Wording</dt>
              <dd>A hash-chained, add-only ledger with an independent auditor.</dd>
            </dl>
            <Note icon="lock">If any check fails, the export is refused.</Note>
          </Card>
        </div>
      </div>
      <Card title={certificate} note="Draft wording, to be approved by the law officer">
        <Note>
          The certificate is filled in from the signed records. What the records do not state is left marked for the
          person who signs.
        </Note>
        {offered && (
          <p className="note">
            <a href={`/api/cases/certificate${query}`}>Open the certificate to print it</a>
          </p>
        )}
      </Card>
    </>
  );
}

function CourtPackage({ caseRef }: { caseRef: string }) {
  const [load, retry] = useRecord(caseRef);
  return <Loaded load={load} retry={retry}>{(r) => <CourtPackageView record={r} />}</Loaded>;
}

export function CourtPackageScreen({ caseRef }: { caseRef: string }) {
  return caseRef ? <CourtPackage caseRef={caseRef} /> : <FindCase page="court-packages" trail="Court packages" title="Court packages" />;
}
