// The Super Admin proposes a change of a user (FR-ADM-04, F5.3): a new user, a
// new role or certificate, or closing an account. A second officer confirms it.
import { m, t, words } from "./i18n";
import { useState } from "react";
import { commitUserChange, prepareProposal, prepareReset, type Prepared, type ResetWhat, type Role, type UsersPage } from "./api";
import type { Errors } from "./forms";
import { Field, FieldError } from "./intake";
import { ActionButton, type Outcome } from "./motion";
import { ROLE_NAMES } from "./nav";
import { ensureSitting, failureText, outcomeUnknown, useLeaveSignal } from "./sign";
import { awaitingAuditor } from "./status";
import { sign } from "./signer";
import { Card, Choice, Loaded, Note, useLoad } from "./ui";

export interface UserForm {
  user_id: string;
  name: string;
  role: Role | "";
  active: boolean;
  /** The certificate chain from the chosen file, base64 DER. Empty keeps the registered certificate. */
  chain: string[];
}
export const emptyUserForm = (): UserForm => ({ user_id: "", name: "", role: "", active: true, chain: [] });

const base64 = (bytes: Uint8Array) => btoa(Array.from(bytes, (b) => String.fromCharCode(b)).join(""));

/** A certificate file in text (PEM, one or more) or binary (DER) form. Anything else gives nothing. */
export function certChain(bytes: Uint8Array): string[] {
  const text = new TextDecoder().decode(bytes);
  const blocks = [...text.matchAll(/-----BEGIN CERTIFICATE-----([A-Za-z0-9+/=\s]+)-----END CERTIFICATE-----/g)];
  if (blocks.length) return blocks.map((b) => b[1]!.replace(/\s/g, ""));
  // DER starts with the tag of a sequence.
  return bytes[0] === 0x30 && bytes[1] !== undefined && bytes[1] >= 0x80 ? [base64(bytes)] : [];
}

export function userErrors(f: UserForm, users: UsersPage["users"]): Errors {
  const errors: Errors = {};
  if (!f.user_id.trim()) errors.user_id = t("Enter the user ID.");
  if (!f.name.trim()) errors.name = t("Enter the name.");
  if (!f.role) errors.role = t("Choose the role.");
  if (f.chain.length === 0 && !users.some((u) => u.user_id === f.user_id.trim())) errors.chain = t("Attach the DSC certificate of the new user.");
  return errors;
}

export const userRecord = (f: UserForm) => ({
  user_id: f.user_id.trim(), name: f.name.trim(), role: f.role as Role, active: f.active, ...(f.chain.length && { chain: f.chain }),
});

/** The form for the user chosen in the list, "" being a new one. A certificate chosen before belongs to nobody now. */
export function pickedUser(users: UsersPage["users"], id: string): UserForm {
  const u = users.find((x) => x.user_id === id);
  return u ? { user_id: u.user_id, name: u.name, role: u.role, active: u.active, chain: [] } : emptyUserForm();
}

/** Signs and saves the proposal that `prepare` asks the server for. A second officer confirms it. */
export async function signProposal(prepare: () => Promise<Prepared>, signal: AbortSignal): Promise<Outcome> {
  let sent = false;
  try {
    await ensureSitting(signal);
    const prepared = await prepare();
    const { chain, signatures } = await sign([prepared.content], signal);
    sent = true;
    const { block } = await commitUserChange({ id: prepared.id, chain, signature: signatures[0] ?? "" });
    return { ok: true, message: awaitingAuditor(t("Proposed and saved as block {n}. It takes effect when a second officer confirms it.", { n: block })) };
  } catch (e) {
    const saved = outcomeUnknown(e, sent) ? t("It is not known whether this was saved. Open the page again before you sign.") : t("Nothing was saved.");
    return { ok: false, message: `${saved} ${failureText(e)}` };
  }
}

export function ProposeForm({ users }: { users: UsersPage["users"] }) {
  const leave = useLeaveSignal();
  const [form, set] = useState(emptyUserForm);
  const [shown, setShown] = useState(false);
  const [fileError, setFileError] = useState("");
  const errors = userErrors(form, users);
  const see: Errors = shown ? errors : {};
  const existing = users.find((u) => u.user_id === form.user_id);
  const read = async (file?: File) => {
    const chain = file ? certChain(new Uint8Array(await file.arrayBuffer())) : [];
    setFileError(file && chain.length === 0 ? t("This file is not a certificate.") : "");
    set((f) => ({ ...f, chain }));
  };
  return (
    <Card title={t("Propose a change")} note={t("A second officer confirms it")}>
      <div className="form">
        <label className="field">
          {t("User")}
          <select
            value={existing ? form.user_id : ""}
            onChange={(ev) => {
              set(pickedUser(users, ev.target.value));
              setFileError("");
            }}
          >
            <option value="">{t("New user")}</option>
            {users.map((u) => <option key={u.user_id} value={u.user_id}>{u.name} ({u.user_id})</option>)}
          </select>
        </label>
        <Field label={t("User ID")} value={form.user_id} set={(user_id) => set({ ...form, user_id })} error={see.user_id} />
        <Field label={t("Name")} value={form.name} set={(name) => set({ ...form, name })} error={see.name} />
        <label className="field">
          {t("Role")}
          <select value={form.role} onChange={(ev) => set({ ...form, role: ev.target.value as Role })} aria-invalid={see.role ? true : undefined}>
            <option value="">{t("Choose the role")}</option>
            {Object.entries(ROLE_NAMES).map(([code, name]) => <option key={code} value={code}>{t(name)}</option>)}
          </select>
          <FieldError message={see.role} />
        </label>
        <Choice legend={t("Account")} name="account" value={form.active ? "active" : "closed"} onChange={(v) => set({ ...form, active: v === "active" })}
          options={words([["active", m("Active")], ["closed", m("Deactivate")]])} />
        <label className="field">
          {t(existing ? "DSC certificate file (only for a new certificate)" : "DSC certificate file")}
          {/* A new field for each user chosen, so that it names no file of another one. */}
          <input key={`file of ${existing ? form.user_id : ""}`} type="file" accept=".cer,.crt,.der,.pem" onChange={(ev) => void read(ev.target.files?.[0])} />
          <FieldError message={fileError || see.chain} />
        </label>
      </div>
      <Note icon="usb">{t("Your signing program shows what you sign, with the fingerprint of the certificate.")}</Note>
      <div className="card-foot">
        {Object.keys(errors).length ? (
          <button type="button" className="btn primary" onClick={() => setShown(true)}>{t("Sign")}</button>
        ) : (
          <ActionButton className="primary" icon="usb" signs once resetKey={JSON.stringify(form)} act={() => signProposal(() => prepareProposal(userRecord(form)), leave())}>{t("Sign")}</ActionButton>
        )}
      </div>
    </Card>
  );
}

/** A forgotten password or a lost authenticator device (FR-ADM-04). Without `users` the ID is typed: the Lab
 * Manager, who proposes it for a Super Admin, has no list of accounts. */
export function ResetForm({ users }: { users?: UsersPage["users"] }) {
  const leave = useLeaveSignal();
  const [form, set] = useState<{ user_id: string; what: ResetWhat | ""; reason: string }>({ user_id: "", what: "", reason: "" });
  const [shown, setShown] = useState(false);
  const { what } = form;
  const errors: Errors = {};
  if (!form.user_id.trim()) errors.user_id = users ? t("Choose the user.") : t("Enter the user ID.");
  if (!what) errors.what = t("Choose what is reset.");
  if (!form.reason.trim()) errors.reason = t("Enter the reason.");
  const see: Errors = shown ? errors : {};
  return (
    <Card title={t("Reset a sign-in")} note={t("A second officer confirms it")}>
      <div className="form">
        {users ? (
          <label className="field">
            {t("User")}
            <select value={form.user_id} onChange={(ev) => set({ ...form, user_id: ev.target.value })} aria-invalid={see.user_id ? true : undefined}>
              <option value="">{t("Choose the user")}</option>
              {users.filter((u) => u.active && u.role !== "super_admin").map((u) => <option key={u.user_id} value={u.user_id}>{u.name} ({u.user_id})</option>)}
            </select>
            <FieldError message={see.user_id} />
          </label>
        ) : (
          <Field label={t("User ID of the Super Admin")} value={form.user_id} set={(user_id) => set({ ...form, user_id })} error={see.user_id} />
        )}
        <Choice legend={t("What is reset")} name="reset" value={what} onChange={(v) => set({ ...form, what: v })}
          options={words([["password", m("Password")], ["authenticator", m("Authenticator device")], ["both", m("Both")]])} />
        <FieldError message={see.what} />
        <Field label={t("Reason")} value={form.reason} set={(reason) => set({ ...form, reason })} maxLength={500} error={see.reason} />
      </div>
      <Note>
        {t("For a forgotten password or a lost device. After the second officer confirms, the old one stops working and the officer sets a new one with the own DSC within 24 hours. The reason is kept in the ledger: do not write a password in it. A lost DSC token is another change: the certificate file, above.")}
      </Note>
      <div className="card-foot">
        {Object.keys(errors).length || !what ? (
          <button type="button" className="btn primary" onClick={() => setShown(true)}>{t("Sign")}</button>
        ) : (
          <ActionButton className="primary" icon="usb" signs once resetKey={JSON.stringify(form)}
            act={() => signProposal(() => prepareReset({ user_id: form.user_id.trim(), what, reason: form.reason.trim() }), leave())}>{t("Sign")}</ActionButton>
        )}
      </div>
    </Card>
  );
}

export function ProposeUser() {
  const [load, retry] = useLoad<UsersPage>("/api/users");
  return <Loaded load={load} retry={retry}>{(d) => <><ProposeForm users={d.users} /><ResetForm users={d.users} /></>}</Loaded>;
}
