// The erasure of the files of a closed case (FR-RET-02). The Lab Manager fills the order and signs; the Team Lead
// named in it signs next. The rules are the server's (server/internal/workflow/erasure.go).
import { m, t, words } from "./i18n";
import { useState } from "react";
import { Area, FilePick, Pickone } from "./forms";
import type { CaseRecord } from "./record";
import { SignButton } from "./sign";
import { Card } from "./ui";

export interface ErasureForm {
  ground: "period_over" | "court_order" | "";
  reason: string;
  method: "clear" | "purge" | "destroy" | "";
  mediaBy: string;
  teamLead: string;
  orderNo: string;
  order: { sha256: string } | null;
}

/** The data of erasure.ordered, or null while something it needs is missing. */
export function erasureData(f: ErasureForm) {
  const court = f.ground === "court_order";
  if (!f.ground || !f.reason.trim() || !f.method || !f.mediaBy.trim() || !f.teamLead || (court && (!f.orderNo.trim() || !f.order))) {
    return null;
  }
  return {
    ground: f.ground, reason: f.reason.trim(), method: f.method, media_by: f.mediaBy.trim(), team_lead: f.teamLead,
    ...(court && { order_no: f.orderNo.trim(), order: { alg: "SHA-256", sha256: f.order!.sha256 } }),
  };
}

const EMPTY: ErasureForm = { ground: "", reason: "", method: "", mediaBy: "", teamLead: "", orderNo: "", order: null };

export function OrderErasure({ data }: { data: CaseRecord }) {
  const [form, setForm] = useState(EMPTY);
  const [file, setFile] = useState<{ name: string; size: number; sha256: string }>();
  const set = (change: Partial<ErasureForm>) => setForm((f) => ({ ...f, ...change }));
  const body = erasureData(form);
  return (
    <Card title={t("Order erasure of the files")} note={t("The record of the case and the fingerprints stay")}>
      <div className="form one">
        <Pickone legend={t("Ground")} name="erasure-ground" value={form.ground} set={(ground) => set({ ground })}
          options={words([["period_over", m("The retention period is over")], ["court_order", m("Court order")]])} />
        {form.ground === "court_order" && (
          <>
            <label className="field">
              {t("Number of the court order")}
              <input type="text" value={form.orderNo} onChange={(ev) => set({ orderNo: ev.target.value })} />
            </label>
            <FilePick label={t("Attach the court order")} files={file ? [file] : []}
              onPicked={(f) => { setFile(f); set({ order: f }); }}
              onRemove={() => { setFile(undefined); set({ order: null }); }} />
          </>
        )}
        <Area label={t("Reason for the erasure")} value={form.reason} set={(reason) => set({ reason })} />
        <Pickone legend={t("What is to be done with the media (NIST SP 800-88)")} name="erasure-method" value={form.method}
          set={(method) => set({ method })} options={words([["clear", m("Clear")], ["purge", m("Purge")], ["destroy", m("Destroy")]])} />
        <label className="field">
          {t("Who does it")}
          <input type="text" value={form.mediaBy} onChange={(ev) => set({ mediaBy: ev.target.value })} />
        </label>
        <Pickone legend={t("Team Lead who signs after you")} name="erasure-lead" value={form.teamLead} set={(teamLead) => set({ teamLead })}
          options={(data.team_leads ?? []).map((t) => [t.user_id, t.name])} />
        <p className="sub">
          {t("The system deletes the files of this case from its two stores when the erasure command is run on the server. It does not clear or destroy a disk: the person named above does that.")}
        </p>
        <div className="card-foot">
          <SignButton disabled={!body} actions={body ? [{ action: "erasure.ordered", case_ref: data.case_ref, data: body }] : []} />
          <span className="sub">{t("This cannot be undone once the files are removed.")}</span>
        </div>
      </div>
    </Card>
  );
}

const METHODS: Record<string, string> = { clear: m("clear"), purge: m("purge"), destroy: m("destroy") };

export function Erased({ erasure }: { erasure: NonNullable<CaseRecord["erasure"]> }) {
  const left = erasure.files_remaining;
  return (
    <Card title={left === 0 ? t("The files of this case are erased") : t("The files of this case are ordered to be erased")}>
      <p>
        {t("Ground: {ground}.", { ground: erasure.order_no ? t("court order {no}", { no: erasure.order_no }) : t("the retention period is over") })}
        <span className="sub">{t("Reason: {reason}", { reason: erasure.reason })}</span>
        <span className="sub">{t("Ordered for the media: {method}, by {name}", { method: erasure.method in METHODS ? t(METHODS[erasure.method]!) : erasure.method, name: erasure.media_by })}</span>
      </p>
      <p>
        {left === undefined ? t("The number of files of the case that are still stored cannot be counted now. Tell the administrator.")
          : left === 0 ? t("No file of the case is left in the storage.")
          : t(left === 1
              ? "{n} file is still in the storage. A file that another case names stays until that case is erased too. The other files are removed when the erasure command is run on the server."
              : "{n} files are still in the storage. A file that another case names stays until that case is erased too. The other files are removed when the erasure command is run on the server.", { n: left })}
      </p>
    </Card>
  );
}
