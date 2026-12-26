// Court packages (ui-spec, mockup court-package.png): the export of one released case and the print of its
// certificate. Both are plain links to the server, which makes every check again and answers a refusal in its own
// words. The page claims no result of a check: it has not run one.
import { t } from "./i18n";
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
  const system = t("this system's own records");
  if (old) {
    return [
      ...items.map((i) => ({ part: t("Certificate, item {mark}", { mark: i.mark }), by: t("Who signs is to be settled with the law officer") })),
      { part: t("Certificate, {what}", { what: system }), by: t("Lab Manager") },
    ];
  }
  return [
    ...items.flatMap((i) => [
      { part: t("Part A, item {mark}", { mark: i.mark }), by: t("The party: the person in charge of the device or of the source") },
      { part: t("Part B, item {mark}", { mark: i.mark }), by: i.report ? t("The expert: {name}", { name: i.report.by }) : t("The expert") },
    ]),
    { part: t("Part A, {what}", { what: system }), by: t("Lab Manager") },
    { part: t("Part B, {what}", { what: system }), by: t("The expert") },
  ];
}

const contents = (certificate: string) => [
  { document: t("Released reports"), check: t("Each stored file is read again and its fingerprint compared") },
  { document: t("Custody timeline"), check: t("Written from the ledger blocks of the case") },
  { document: t("Case blocks, case root and proofs"), check: t("Numbered, with the count signed by the Auditor") },
  { document: t("Auditor's signed checkpoint"), check: t("Must cover every block in the package") },
  { document: t("File fingerprints"), check: t("SHA-256, listed from the signed blocks") },
  { document: certificate, check: t("Filled in from the case record; the signatures are added on paper") },
  { document: t("Incidents of this case"), check: t("Every incident and hold on record is printed") },
];

export function CourtPackageView({ record }: { record: CaseRecord }) {
  const ref = record.case_ref;
  const query = `?case=${encodeURIComponent(ref)}`;
  const old = record.registration.data.case.pending_before_2024_07_01 === true;
  const certificate = old ? t("Section 65B certificate") : t("Section 63 certificate, Part A and Part B");
  // A reopened case keeps its released reports until the amended ones are released.
  const released = RELEASED.includes(record.status) || record.reopened !== undefined;
  const offered = released && !record.on_hold;
  return (
    <>
      <PageHead trail={t("Court packages › {ref}", { ref })} title={t("Court package · Case {ref}", { ref })}>
        {offered && (
          <a className="btn primary" href={`/api/cases/court-package${query}`}>
            <Icon name="file" size={16} />
            {t("Export draft")}
          </a>
        )}
      </PageHead>
      {record.on_hold && <HeldBanner />}
      {!released && !record.on_hold && (
        <Banner icon="clock" title={t("No court package yet")}>{t("A court package is made after the reports of the case are released.")}</Banner>
      )}
      <div className="columns">
        <Card title={t("Contents")} note={t("Checked again at every export")}>
          <Table
            label={t("Contents")}
            empty={t("Nothing.")}
            rows={contents(certificate)}
            rowKey={(c) => c.document}
            columns={[
              { head: t("Document"), cell: (c) => <strong>{c.document}</strong> },
              { head: t("Check at export"), cell: (c) => c.check },
            ]}
          />
          <Note>{t("The check program, cms-verify, is not inside the ZIP file. The court or the defence gets it separately.")}</Note>
        </Card>
        <div className="stack">
          <Card title={t("Law that applies")}>
            <dl className="pairs">
              <dt>{t("Law")}</dt>
              <dd><strong>{old ? t("Section 65B, Indian Evidence Act, 1872") : t("BSA Section 63")}</strong></dd>
            </dl>
            <Note>{t("As recorded at registration, confirmed by the Lab Manager.")}</Note>
          </Card>
          <Card title={t("Signatures needed")}>
            <ul>
              {signatures(record, old).map((s) => (
                <li className="row" key={s.part}>
                  <span className="grow">
                    {s.part}
                    <span className="sub">{s.by}</span>
                  </span>
                  <Status kind="waiting" label={t("Awaiting")} />
                </li>
              ))}
            </ul>
          </Card>
          <Card title={t("How the record is described")}>
            <dl className="pairs">
              <dt>{t("Wording")}</dt>
              <dd>{t("A hash-chained, add-only ledger with an independent auditor.")}</dd>
            </dl>
            <Note icon="lock">{t("If any check fails, the export is refused.")}</Note>
          </Card>
        </div>
      </div>
      <Card title={certificate} note={t("Draft, to be looked at by a law officer")}>
        <Note>
          {t("The certificate is filled in from the signed records. What the records do not state is left marked for the person who signs.")}
        </Note>
        {offered && (
          <p className="note">
            <a href={`/api/cases/certificate${query}`}>{t("Open the certificate to print it")}</a>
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
  return caseRef ? <CourtPackage caseRef={caseRef} /> : <FindCase page="court-packages" trail={t("Court packages")} title={t("Court packages")} />;
}
