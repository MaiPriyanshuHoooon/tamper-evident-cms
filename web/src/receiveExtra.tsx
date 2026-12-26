// What receipt needs beside the devices that match (step 6, F5.3): recording a
// seal that differs, and checking and receiving each uploaded file.
import { m, t, tx, words } from "./i18n";
import { useState } from "react";
import type { Receiving } from "./api";
import { readFingerprint } from "./files";
import { FilePick, print } from "./forms";
import { Field } from "./intake";
import type { Attached } from "./intakeData";
import { SignButton, type Signable } from "./sign";
import { BrokenSeal, numberDiffers, sealBroken, sealOf, type Seen, type SeenByMark } from "./signing";
import { Status } from "./status";
import { Card, Choice, Hash, Note } from "./ui";

type Item = Receiving["items"][number];
const NOT_SEEN: Seen = { seal: "", intact: "" };

/** item.mismatch for every device whose seal number differs: both values, as typed and as registered. */
export function sealMismatch(r: Receiving, seen: SeenByMark): Signable | null {
  const wrong = r.items.flatMap((i) => {
    const s = seen[i.mark]?.seal ?? "";
    return !i.upload && s !== "" && s !== i.seal_no ? [{ mark: i.mark, kind: "seal", registered: i.seal_no, seen: s }] : [];
  });
  return wrong.length ? { action: "item.mismatch", case_ref: r.case_ref, data: { items: wrong.map((w) => w.mark), mismatches: wrong } } : null;
}

export function MismatchSign({ data, seen }: { data: Receiving; seen: SeenByMark }) {
  const record = sealMismatch(data, seen);
  if (!record) return null;
  return (
    <div className="card-foot">
      <SignButton actions={[record]} />
      <span className="sub">{t("Record the mismatch of the seal. You sign the registered and the found number.")}</span>
    </div>
  );
}

/** The receipt of one uploaded file, or the record of its mismatch, or null until it is checked. */
export function uploadStep(r: Receiving, item: Item, seen: Seen, computed?: Attached): Signable | null {
  const registered = item.sha256;
  if (!registered || !computed || !seen.seal) return null;
  const sealWrong = seen.seal !== item.seal_no;
  const fileWrong = computed.sha256 !== registered;
  if (sealWrong || fileWrong) {
    const mismatches = [
      ...(sealWrong ? [{ mark: item.mark, kind: "seal", registered: item.seal_no, seen: seen.seal }] : []),
      ...(fileWrong ? [{ mark: item.mark, kind: "fingerprint", registered: print(registered), computed: print(computed.sha256) }] : []),
    ];
    return { action: "item.mismatch", case_ref: r.case_ref, data: { items: [item.mark], mismatches } };
  }
  const seal = sealOf(item.seal_no, seen);
  if (!seal) return null;
  return {
    action: "items.received",
    case_ref: r.case_ref,
    data: {
      items: [item.mark],
      upload: true,
      handed_over_by: { name: r.handed_over_by },
      receipts: [{ mark: item.mark, seal, fingerprint: { computed: print(computed.sha256), registered: print(registered) } }],
    },
  };
}

export function UploadCard({ data, item, seen, computed, onSeen, onPicked }: {
  data: Receiving;
  item: Item;
  seen: Seen;
  computed?: Attached;
  onSeen: (s: Seen) => void;
  onPicked: (f?: Attached) => void;
}) {
  const step = uploadStep(data, item, seen, computed);
  const differs = computed && item.sha256 !== computed.sha256;
  const mismatch = step?.action === "item.mismatch";
  return (
    <Card title={t("Item {mark} · uploaded file", { mark: item.mark })} note={item.description}>
      {!item.sha256 && <Status kind="mismatch" label={t("No fingerprint is registered for this file. Do not receive it. Tell the Lab Manager.")} />}
      {item.sha256 && (
        <div className="form one">
          <p className="sub">{tx("Registered seal {seal}. Registered fingerprint {hash}", { seal: <span className="mono">{item.seal_no}</span>, hash: <Hash value={item.sha256} /> })}</p>
          <Field label={t("Seal number on item {mark}", { mark: item.mark })} value={seen.seal} set={(seal) => onSeen({ ...seen, seal: seal.trim() })} className="mono" />
          <Choice legend={t("Seal of item {mark}", { mark: item.mark })} name={`upload-seal-${item.mark}`} value={seen.intact} onChange={(intact) => onSeen({ ...seen, intact })} options={words([["yes", m("Intact")], ["no", m("Not intact")]])} />
          <FilePick label={t("Read your copy of the file of item {mark}", { mark: item.mark })} read={readFingerprint} files={computed ? [computed] : []} onPicked={onPicked} onRemove={() => onPicked(undefined)} />
          {numberDiffers(item.seal_no, seen) && <Status kind="mismatch" label={t("The seal does not match. Do not receive this item. Tell the Lab Manager.")} />}
          {sealBroken(item.seal_no, seen) && !differs && <BrokenSeal mark={item.mark} seen={seen} onSeen={onSeen} />}
          {differs && <Status kind="mismatch" label={t("The file does not match the registered fingerprint. Do not receive this item. Tell the Lab Manager.")} />}
          <div className="card-foot">
            <SignButton disabled={!step} actions={step ? [step] : []} />
            <span className="sub">{mismatch ? t("Record the mismatch. You sign the registered and the found value.") : t("Type the seal number, say whether the seal is intact and read the file, then sign.")}</span>
          </div>
        </div>
      )}
    </Card>
  );
}

export function Uploads({ data, seen, onSeen }: { data: Receiving; seen: SeenByMark; onSeen: (mark: string, s: Seen) => void }) {
  const [computed, setComputed] = useState<Record<string, Attached | undefined>>({});
  const uploads = data.items.filter((i) => i.upload);
  if (uploads.length === 0) return null;
  return (
    <div className="stack">
      <Note>{t("Each uploaded file is checked and signed on its own.")}</Note>
      {uploads.map((i) => (
        <UploadCard key={i.mark} data={data} item={i} seen={seen[i.mark] ?? NOT_SEEN} computed={computed[i.mark]}
          onSeen={(s) => onSeen(i.mark, s)} onPicked={(f) => setComputed((all) => ({ ...all, [i.mark]: f }))} />
      ))}
    </div>
  );
}
