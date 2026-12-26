// The technical review of the Team Lead (step 8) and the final review of the Lab
// Manager (step 9), F5.3: approve, or return items with a reason. No mockup
// exists: a plain page from the existing cards.
import { m, t } from "./i18n";
import { useState } from "react";
import type { LabManagerDashboard, TeamLeadDashboard } from "./api";
import { CorrectionsCard } from "./correct";
import { Area, CaseList, HeldBanner, NothingHere, print, PRIORITY, SignForm, type Errors } from "./forms";
import { FieldError } from "./intake";
import { useRecord, type CaseItem, type CaseRecord } from "./record";
import { SignButton } from "./sign";
import { itemStatus, Status } from "./status";
import { Card, Loaded, Note, PageHead, Table, useLoad } from "./ui";

export type Stage = "technical" | "final";

const STAGE = {
  technical: {
    title: m("Technical review"), page: "technical-review", state: "tech_review",
    approve: "review.approved", returns: "review.returned", sign: m("Approve the reports"),
    other: m("Another Team Lead, or an officer acting as Team Lead,"),
  },
  final: {
    title: m("Final review"), page: "final-review", state: "final_review",
    approve: "report.released", returns: "final.returned", sign: m("Release the report"),
    other: m("Another Lab Manager, or an officer acting as Lab Manager,"),
  },
} as const;

export interface ReviewForm {
  back: Record<string, boolean>;
  reasons: Record<string, string>;
}
export const emptyReview = (): ReviewForm => ({ back: {}, reasons: {} });

const current = (r: CaseRecord) => r.items.filter((i) => i.status !== "removed");

/** The uploaded files of the case: the release records each as kept (D-76). */
const uploads = (r: CaseRecord) => current(r).filter((i) => i.type === "digital_files");

/** Every item with the report that is approved or released, or null while an item has neither. A release says of each
    uploaded file that it is kept. */
export function approveData(r: CaseRecord, release = false) {
  const items = current(r).map((i) => {
    const kept = release && i.type === "digital_files" ? { kept: true } : {};
    return i.status === "not_examined" ? { mark: i.mark, not_examined: true, ...kept }
      : i.status === "reported" && i.report ? { mark: i.mark, report: print(i.report.sha256), ...kept }
      : null;
  });
  return items.length > 0 && items.every(Boolean) ? { items } : null;
}

const chosen = (f: ReviewForm) => Object.keys(f.back).filter((mark) => f.back[mark]);

export function returnErrors(f: ReviewForm): Errors {
  const marks = chosen(f);
  if (marks.length === 0) return { items: t("Choose at least one item to return.") };
  return Object.fromEntries(marks.filter((m) => !f.reasons[m]?.trim()).map((m) => [m, t("Give the reason for returning this item.")]));
}

export const returnData = (f: ReviewForm) => ({
  items: chosen(f),
  reasons: chosen(f).map((mark) => ({ mark, reason: (f.reasons[mark] ?? "").trim() })),
});

export function ReviewView({ data, stage, form, set, shown, onShow }: {
  data: CaseRecord;
  stage: Stage;
  form: ReviewForm;
  set: (f: ReviewForm) => void;
  shown: boolean;
  onShow: () => void;
}) {
  const s = STAGE[stage];
  const approve = approveData(data, stage === "final");
  const keeps = stage === "final" ? uploads(data).map((i) => i.mark) : [];
  const errors = returnErrors(form);
  const see: Errors = shown ? errors : {};
  const items = current(data);
  const held = data.items.filter((i) => i.held_by_you).map((i) => i.mark);
  const file = (mark: string, kind: "report" | "log") =>
    `/api/cases/file?case=${encodeURIComponent(data.case_ref)}&mark=${encodeURIComponent(mark)}&kind=${kind}`;
  return (
    <>
      <PageHead trail={`${t(s.title)} › ${data.case_ref}`} title={t("{stage} · Case {ref}", { stage: t(s.title), ref: data.case_ref })}>
        <span>{data.title}</span>
      </PageHead>
      {data.on_hold && <HeldBanner />}
      <div className="stack">
        <CorrectionsCard data={data} />
        <Card title={t("Reports of this case")} note={t("Every fingerprint below is part of what you sign")}>
          <Table<CaseItem>
            label={t("Reports of this case")}
            empty={t("This case has no item.")}
            rows={items}
            rowKey={(i) => i.mark}
            columns={[
              { head: t("Mark"), cell: (i) => <span className="mono">{i.mark}</span> },
              { head: t("Item"), cell: (i) => <strong>{i.description}</strong> },
              { head: t("Analyst"), cell: (i) => i.report?.by ?? (i.analyst || "—") },
              { head: t("Tool"), cell: (i) => (i.report ? `${i.report.tool} ${i.report.tool_version}` : "—") },
              { head: t("Report fingerprint (SHA-256)"), cell: (i) => (i.report ? <span className="mono full-hash">{i.report.sha256}</span> : "—") },
              {
                head: t("Files"),
                // A new window, so that a refusal does not take the place of this page.
                cell: (i) => (i.report && i.status === "reported" && !data.on_hold ? (
                  <>
                    <a href={file(i.mark, "report")} target="_blank" rel="noopener">{t("Report")}<span className="sr-only">{" "}{t("of item {mark}", { mark: i.mark })}</span></a>
                    <br />
                    <a href={file(i.mark, "log")} target="_blank" rel="noopener">{t("Tool log")}<span className="sr-only">{" "}{t("of item {mark}", { mark: i.mark })}</span></a>
                  </>
                ) : "—"),
              },
              { head: t("Status"), cell: (i) => <Status {...itemStatus(i.status, data.on_hold)} /> },
            ]}
          />
          {items.filter((i) => i.reopened && i.report?.changes).map((i) => (
            <p className="note" key={i.mark}><strong>{t("What changed in item {mark}:", { mark: i.mark })}{" "}</strong><span>{i.report!.changes}</span></p>
          ))}
          <Note>{data.on_hold ? t("The report files cannot be opened while the case is on hold.") : t("A file is checked against its fingerprint before it is given to you.")}</Note>
        </Card>
        {held.length > 0 && (
          <Note icon="warning">
            {t("You may not review this case: you were the analyst of item {marks}. {other} does this review.", { marks: held.join(", "), other: t(s.other) })}
          </Note>
        )}
        {!data.on_hold && held.length === 0 && (
          <div className="columns">
            <Card title={t("Approve")}>
              <Note icon="usb">{t("You sign the list above: each item with its report, or as not examined.")}</Note>
              {keeps.length > 0 && (
                <Note>{t(keeps.length > 1 ? "Uploaded files are not returned. With this signature items {marks} are recorded as kept." : "Uploaded files are not returned. With this signature item {marks} is recorded as kept.", { marks: keeps.join(", ") })}</Note>
              )}
              <div className="card-foot">
                <SignButton disabled={!approve} actions={approve ? [{ action: s.approve, case_ref: data.case_ref, data: approve }] : []} />
                <span className="sub">{t(s.sign)}</span>
              </div>
            </Card>
            <Card title={t("Return for changes")}>
              <div className="form one" data-form>
                <fieldset className="pick-field">
                  <legend>{t("Items to return")}</legend>
                  {items.filter((i) => i.status === "reported").map((i) => (
                    <div className="receipt" key={i.mark}>
                      <label className="confirm">
                        <input type="checkbox" checked={form.back[i.mark] === true}
                          onChange={(ev) => set({ ...form, back: { ...form.back, [i.mark]: ev.target.checked } })} />
                        {t("Return item {mark}, {description}", { mark: i.mark, description: i.description })}
                      </label>
                      {form.back[i.mark] && (
                        <Area label={t("Reason for returning item {mark}", { mark: i.mark })} value={form.reasons[i.mark] ?? ""} error={see[i.mark]}
                          set={(reason) => set({ ...form, reasons: { ...form.reasons, [i.mark]: reason } })} />
                      )}
                    </div>
                  ))}
                  <FieldError message={see.items} />
                </fieldset>
                <div className="card-foot">
                  <SignForm errors={errors} onShow={onShow} actions={() => [{ action: s.returns, case_ref: data.case_ref, data: returnData(form) }]} />
                  <span className="sub">{t("The items go back to their analysts with these reasons.")}</span>
                </div>
              </div>
            </Card>
          </div>
        )}
      </div>
    </>
  );
}

function Review({ caseRef, stage }: { caseRef: string; stage: Stage }) {
  const [load, retry] = useRecord(caseRef);
  const [form, set] = useState(emptyReview);
  const [shown, setShown] = useState(false);
  const s = STAGE[stage];
  return (
    <Loaded load={load} retry={retry}>
      {(d) =>
        d.status === s.state ? (
          <ReviewView data={d} stage={stage} form={form} set={set} shown={shown} onShow={() => setShown(true)} />
        ) : (
          <NothingHere title={t("Case {ref}", { ref: d.case_ref })}>{t(stage === "technical" ? "This case is not waiting for the technical review." : "This case is not waiting for the final review.")}</NothingHere>
        )
      }
    </Loaded>
  );
}

function TechnicalList({ path }: { path: string }) {
  const [load, retry] = useLoad<TeamLeadDashboard>(path);
  return (
    <Loaded load={load} retry={retry}>
      {(d) => (
        <CaseList title={t("Technical review")} page="technical-review" empty={t("No case is waiting for your review.")} open={() => t("Review")}
          rows={d.review ?? []} columns={[{ head: t("Priority"), cell: (c) => t(PRIORITY[c.priority]) }]} />
      )}
    </Loaded>
  );
}

function FinalList({ path }: { path: string }) {
  const [load, retry] = useLoad<LabManagerDashboard>(path);
  return (
    <Loaded load={load} retry={retry}>
      {(d) => (
        <CaseList title={t("Final review")} page="final-review" empty={t("No case is waiting for the final review.")} open={() => t("Review")}
          rows={d.cases.filter((c) => c.status === "final_review")} />
      )}
    </Loaded>
  );
}

export const ReviewScreen = ({ caseRef, stage, path }: { caseRef: string; stage: Stage; path: string }) =>
  caseRef ? <Review key={`${stage} ${caseRef}`} caseRef={caseRef} stage={stage} /> : stage === "technical" ? <TechnicalList path={path} /> : <FinalList path={path} />;
