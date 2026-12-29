// Findings of the code review of M5 (docs/08-reviews/M5-screens.md). Without a browser the clicks cannot be
// made here, so what a click decides is tested; the clicks themselves were checked in a browser.
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { setWords, useWords } from "./search";
import { changePage, endedSession, firstAddress, followPage, meReader } from "./App";
import { isSigning, whileSigning } from "./busy";
import { CaseDetails, draftBody, ItemEditor, leaveItem, Review, SaveDraft, withOpenItem, type Doc } from "./intake";
import { EMPTY_DETAILS, itemFieldProblems, newItem, NO_CONDITION } from "./intakeData";
import { fromDraft, type Draft } from "./reopen";
import { ConditionFields, FilePick } from "./forms";
import { LabAlertsView } from "./labAlerts";
import { hasUnsaved, markSaved, markTyped, mayLeave } from "./leave";
import { ClockRecordsView } from "./clockRecords";
import { MaintenancePageView, MaintenanceView } from "./maintenance";
import { ActionButton, settled, shownState, type Outcome } from "./motion";
import { Layout, parentOf } from "./ui";
import { pickedUser, ProposeForm } from "./userChange";
import { SignButton } from "./sign";
import { CosignView, refreshTick } from "./waiting";
import { AUDITOR_SCREENS } from "./auditor/screens";
import type { Role } from "./api";
import { entries, href, MENUS } from "./nav";
import { SCREENS } from "./screens";
import { tabTitle } from "./ui";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => true,
  sign: vi.fn(async (contents: string[]) => ({ chain: ["CERT"], signatures: contents.map(() => "SIG") })),
}));

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const me = { user_id: "u", role: "io" as const, name: "N" };
const noop = () => {};

/** A signing that waits for the test to answer it. */
function held() {
  let answer: (o: Outcome) => void = noop;
  const running = whileSigning(() => new Promise<Outcome>((r) => (answer = r)));
  return { running, answer: async (message = "Signed.") => (answer({ ok: true, message }), running) };
}

afterEach(() => vi.unstubAllGlobals());

/** What a component draws, as elements, so that a test can reach what a click would call. */
function drawn(draw: () => ReactNode): ReactNode {
  let out: ReactNode;
  const Probe = () => ((out = draw()), null);
  renderToString(<Probe />);
  return out;
}
type Found = ReactElement<Record<string, any>>;
function all(node: ReactNode, is: (e: Found) => boolean): Found[] {
  if (Array.isArray(node)) return node.flatMap((n) => all(n, is));
  if (!isValidElement(node)) return [];
  const e = node as Found;
  return [...(is(e) ? [e] : []), ...Object.values(e.props).flatMap((v) => all(v as ReactNode, is))];
}
/** Draws the component of this name that is inside `node`. */
function into(node: ReactNode, name: string): ReactNode {
  const [e] = all(node, (x) => typeof x.type === "function" && x.type.name === name);
  if (!e) throw new Error(`${name} is not drawn`);
  return drawn(() => (e.type as (p: unknown) => ReactNode)(e.props));
}

describe("C3: while an act runs", () => {
  it("the button stays busy whatever changes in the form", () => {
    const busy = settled("busy", "", "form 1", "form 1");
    expect(shownState(busy, "form 2").phase).toBe("busy");
  });

  it("the outcome is shown also when the form changed meanwhile, without a tick for the new form", () => {
    const done = settled("done", "Signed and saved as block 7.", "form 1", "form 2");
    expect(shownState(done, "form 2")).toMatchObject({ phase: "idle", message: "Signed and saved as block 7." });
    // A change after the answer takes both away, as before.
    expect(shownState(done, "form 3")).toMatchObject({ phase: "idle", message: "" });
    expect(shownState(settled("done", "Saved.", "a", "a"), "a").phase).toBe("done");
  });

  it("the page cannot be changed while something is signed, and says why and how to stop", async () => {
    const page = () => html(<Layout me={me} active="dashboard"><p>form</p></Layout>);
    expect(page()).not.toContain("inert");
    const signing = held();
    expect(isSigning()).toBe(true);
    expect(page()).toMatch(/class="wrap" inert=""/);
    expect(page()).toContain("Cancel in the signing program");
    await signing.answer();
    expect(isSigning()).toBe(false);
    expect(page()).not.toContain("inert");
  });

  it("a second signing does not start, in this tab or another", async () => {
    const act = vi.fn(async () => ({ ok: true, message: "Signed." }));
    const first = held();
    expect(await whileSigning(act)).toMatchObject({ ok: false });
    await first.answer();
    // Another tab of the browser holds the lock of the browser.
    vi.stubGlobal("navigator", { locks: { request: async (_n: string, _o: object, run: (l: null) => unknown) => run(null) } });
    expect((await whileSigning(act)).message).toContain("another tab");
    expect(act).not.toHaveBeenCalled();
    expect(isSigning()).toBe(false);
  });

  it("the Back button does not leave the page while something is signed", async () => {
    const show = vi.fn();
    const win = { location: { hash: "#/dashboard" }, history: { pushState: vi.fn() }, confirm: () => true };
    const signing = held();
    changePage("#/new-case", win, show);
    expect(show).not.toHaveBeenCalled();
    expect(win.history.pushState).toHaveBeenCalledWith(null, "", "#/new-case");
    await signing.answer();
    changePage("#/new-case", win, show);
    expect(show).toHaveBeenCalledWith("#/dashboard");
  });

  it("no way forward leads to the pages of the officer before, also from the first page", () => {
    const win = { location: { hash: "", pathname: "/" }, history: { pushState: vi.fn() } };
    firstAddress(win);
    expect(win.history.pushState).toHaveBeenCalledWith(null, "", "/");
  });

  it("the words of the search are forgotten on every page but Find cases", () => {
    const Words = () => <>{useWords()}</>;
    const to = (hash: string) => changePage("#/new-case", { location: { hash }, history: { pushState: vi.fn() }, confirm: () => true }, () => {});
    setWords("A name");
    to("#/search");
    expect(renderToString(<Words />)).toBe("A name");
    to("#/dashboard");
    expect(renderToString(<Words />)).toBe("");
  });
});

const partA: Doc = { kind: "source_part_a", mark: "A", name: "part-a.pdf", size: 1, sha256: "aa".repeat(32) };
const upload: Doc = { kind: "other", mark: "A", name: "export.zip", size: 1, sha256: "bb".repeat(32) };
const letter: Doc = { kind: "request_letter", name: "letter.pdf", size: 1, sha256: "cc".repeat(32) };
const noLock = { kind: "pin" as const, value: "" };

describe("C4: the open item is dropped for another one", () => {
  const open = { item: newItem("digital_files", "A"), lock: noLock, filed: [] as Doc[] };

  it("asks first when it holds something, and keeps it when the officer says no", () => {
    for (const held of [
      { ...open, item: { ...open.item, seal_no: "S-1" } },
      { ...open, lock: { kind: "pin" as const, value: "12" } },
    ]) {
      const ask = vi.fn((_question: string) => false);
      expect(leaveItem(held, [], [letter], ask)).toBeNull();
      expect(ask).toHaveBeenCalledOnce();
    }
    const ask = vi.fn(() => false);
    expect(leaveItem(open, [], [letter, partA], ask)).toBeNull();
    expect(ask).toHaveBeenCalledOnce();
  });

  it("takes its certificate and uploaded file with it, so the next item of that mark has none", () => {
    expect(leaveItem(open, [], [letter, partA, upload], () => true)).toEqual([letter]);
  });

  it("asks nothing for an item with nothing in it, or a saved item that was not changed", () => {
    const ask = vi.fn(() => false);
    expect(leaveItem(open, [], [letter], ask)).toEqual([letter]);
    const saved = newItem("sim", "A");
    expect(leaveItem({ item: saved, lock: noLock, filed: [partA] }, [saved], [letter, partA], ask)).toEqual([letter, partA]);
    expect(ask).not.toHaveBeenCalled();
  });

  it("gives a saved item back the files it had, when the changes to it are dropped", () => {
    const saved = newItem("sim", "A");
    const changed = { item: { ...saved, seal_no: "S-2" }, lock: noLock, filed: [] as Doc[] };
    expect(leaveItem(changed, [saved], [letter, partA], () => true)).toEqual([letter]);
  });
});

describe("C5: the draft holds the open item", () => {
  it("keeps an item that is not finished, and gives it back when the draft is opened", () => {
    const open = { ...newItem("mobile", "A"), make: "Acme", battery: "4" };
    const body = draftBody(EMPTY_DETAILS, withOpenItem([], open, [], noLock), []);
    const again = fromDraft({ id: "d", case_ref: "", locked: [], items: body.items as Draft["items"] });
    expect(again.items).toMatchObject([{ mark: "A", type: "mobile", make: "Acme", battery: "4", model: "", seized_at: "", power: "" }]);
  });

  it("holds the open form of a saved item, keeps the order, and leaves out a form with nothing in it", () => {
    const a = { ...newItem("sim", "A"), seal_no: "S-1" };
    const b = { ...newItem("sim", "B"), seal_no: "S-2" };
    expect(withOpenItem([a, b], { ...a, seal_no: "S-9" }, [], noLock).map((i) => i.seal_no)).toEqual(["S-9", "S-2"]);
    expect(withOpenItem([a], newItem("sim", "B"), [], noLock)).toEqual([a]);
    expect(withOpenItem([a], null, [], noLock)).toEqual([a]);
    // A certificate alone, or a typed lock alone, is something.
    expect(withOpenItem([], newItem("sim", "A"), [partA], noLock)).toHaveLength(1);
    expect(withOpenItem([], newItem("mobile", "A"), [], { kind: "pin", value: "1" })).toHaveLength(1);
  });
});

describe("C8: a release of a hold is signed", () => {
  const incident = { alert: 7, case_ref: "318/2026", since: "2026-12-15T09:00:00Z", differences: [], content: "Q09OVEVOVA==" };

  it("shows the answer and reads nothing again by itself, so the button does not come back", async () => {
    vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
    const reread = vi.fn();
    const view = drawn(() => LabAlertsView({ data: { alerts: [], incidents: [incident] }, onChanged: reread }));
    const [button] = all(into(view, "Incident"), (e) => e.type === ActionButton);
    expect(button!.props.once).toBe(true);
    expect(await button!.props.act()).toMatchObject({ ok: true, message: expect.stringContaining("Signed.") });
    expect(reread).not.toHaveBeenCalled();
    // The officer reads the page again when the answer has been read.
    const [refresh] = all(view, (e) => e.type === "button" && e.props.children === "Refresh");
    refresh!.props.onClick();
    expect(reread).toHaveBeenCalledOnce();
  });
});

describe("C9: the officer's alerts, old lists and acting are read again", () => {
  const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

  it("with one request at a time, and once more when asked while one was running", async () => {
    const answers: ((r: Response) => void)[] = [];
    vi.stubGlobal("fetch", () => new Promise<Response>((r) => answers.push(r)));
    const apply = vi.fn();
    const read = meReader(apply, noop);
    const first = read();
    void read();
    void read();
    expect(answers).toHaveLength(1);
    answers[0]!(json(200, { ...me, alerts: 1 }));
    await vi.waitFor(() => expect(answers).toHaveLength(2));
    answers[1]!(json(200, { ...me, alerts: 2 }));
    await first;
    expect(apply.mock.calls.map(([m]) => m.alerts)).toEqual([1, 2]);
    expect(answers).toHaveLength(2);
  });

  it("ends the page when the sign-in has ended, and waits while something is signed", async () => {
    const fetch = vi.fn(async () => json(401, {}));
    vi.stubGlobal("fetch", fetch);
    const ended = vi.fn();
    const signing = held();
    await meReader(noop, ended)();
    expect(fetch).not.toHaveBeenCalled();
    await signing.answer();
    await meReader(noop, ended)();
    expect(ended).toHaveBeenCalledOnce();
  });

  it("with the refresh of the lists, only while somebody is at the page", () => {
    const read = vi.fn();
    const tell = vi.fn();
    refreshTick(true, 6 * 60_000, read, tell);
    refreshTick(false, 0, read, tell);
    expect(tell).not.toHaveBeenCalled();
    refreshTick(true, 0, read, tell);
    expect(read).toHaveBeenCalledOnce();
    expect(tell).toHaveBeenCalledOnce();
  });
});

/** An element inside a card or a whole form, as far as the page asks it. */
function field(inside: Partial<Record<".find" | "[data-unit]" | "[data-kept]" | ".card", object>> = {}) {
  const e = { isConnected: true, closest: (selector: keyof typeof inside) => inside[selector] ?? null };
  return e as unknown as Element & { isConnected: boolean };
}
const box = () => ({ isConnected: true });

describe("C12: leaving a form with typed text", () => {
  afterEach(() => markSaved());

  it("is asked about only when something was typed and not saved", () => {
    const ask = vi.fn(() => false);
    expect(mayLeave(ask)).toBe(true);
    markTyped(field({ ".find": box() }));
    markTyped(field({ "[data-kept]": box(), ".card": box() })); // a theme chosen in Settings
    expect(mayLeave(ask)).toBe(true);
    expect(ask).not.toHaveBeenCalled();
    markTyped(field());
    expect(mayLeave(ask)).toBe(false);
    expect(ask).toHaveBeenCalledOnce();
  });

  it("is over for the card that was signed, and not for another card", () => {
    const [a, b] = [box(), box()];
    const [inA, inB] = [field({ ".card": a }), field({ ".card": b })];
    markTyped(inA);
    markTyped(inB);
    markSaved(inA);
    expect(hasUnsaved()).toBe(true);
    markSaved(inB);
    expect(hasUnsaved()).toBe(false);
  });

  it("counts a whole form of several cards as one, and forgets what is no longer on the page", () => {
    const whole = { isConnected: true };
    markTyped(field({ "[data-unit]": whole, ".card": box() }));
    markSaved(field({ "[data-unit]": whole, ".card": box() }));
    expect(hasUnsaved()).toBe(false);
    markTyped(field({ "[data-unit]": whole }));
    whole.isConnected = false;
    expect(hasUnsaved()).toBe(false);
  });

  it("keeps the page when the officer says no to the menu or the Back button", () => {
    const show = vi.fn();
    let stay = false;
    const win = { location: { hash: "#/dashboard" }, history: { pushState: vi.fn() }, confirm: () => !stay };
    stay = true;
    markTyped(field());
    changePage("#/new-case", win, show);
    expect(show).not.toHaveBeenCalled();
    expect(win.history.pushState).toHaveBeenCalledWith(null, "", "#/new-case");
    stay = false;
    changePage("#/new-case", win, show);
    expect(show).toHaveBeenCalledOnce();
    expect(hasUnsaved()).toBe(false);
  });

  it("is told of when the sign-in ends by itself", async () => {
    vi.stubGlobal("fetch", async () => new Response(null, { status: 204 }));
    expect(await endedSession(false, true)).toContain("What you typed on this page and had not saved is lost.");
    expect(await endedSession(false, false)).not.toContain("lost");
  });
});

/** The button that takes out the file of this name, wherever it is inside `node`. */
function takeOut(node: ReactNode, file: string): () => void {
  const [button] = all(drawn(() => node), (e) => typeof e.type === "function" && e.type.name === "RemoveFile" && e.props.name === file);
  if (!button) throw new Error(`no "Remove" at ${file}`);
  return button.props.onRemove;
}

describe("C13: a wrong file is taken out before signing", () => {
  const photo = { name: "front.jpg", size: 1, sha256: "dd".repeat(32) };

  it("at a picked file of any form", () => {
    const onRemove = vi.fn();
    const view = drawn(() => FilePick({ label: "Attach the report", files: [photo], onPicked: noop, onRemove }));
    takeOut(view, photo.name)();
    expect(onRemove).toHaveBeenCalledWith(photo.sha256);
    expect(html(<FilePick label="l" files={[photo]} onPicked={noop} onRemove={noop} />)).toContain('aria-label="Remove front.jpg"');
  });

  it("at a photograph of the condition of an item", () => {
    const set = vi.fn();
    const value = { ...NO_CONDITION, photographs: [photo] };
    const view = drawn(() => ConditionFields({ value, set, errors: {}, at: "A", type: "sim", mark: "A" }));
    const [pick] = all(view, (e) => e.type === FilePick);
    pick!.props.onRemove(photo.sha256);
    expect(set).toHaveBeenCalledWith(value && { ...value, photographs: [] });
  });

  it("at a document, a certificate, an upload and a photograph of New case", () => {
    const removeDoc = vi.fn();
    const details = drawn(() => CaseDetails({ form: EMPTY_DETAILS, set: noop, officer: "N", docs: [letter], addDoc: noop, removeDoc }));
    takeOut(details, letter.name)();
    const set = vi.fn();
    const editor = drawn(() =>
      ItemEditor({
        item: { ...newItem("digital_files", "A"), photographs: [photo] }, lock: noLock, set, setLock: noop, addPartA: noop,
        addUpload: noop, onSave: noop, problems: [], partA: [partA], uploaded: [upload], removeDoc,
      }));
    takeOut(editor, partA.name)();
    takeOut(editor, upload.name)();
    takeOut(editor, photo.name)();
    expect(removeDoc.mock.calls.map(([d]) => d)).toEqual([letter, partA, upload]);
    expect(set).toHaveBeenCalledWith({ photographs: [] });
  });
});

describe("C14: another user is chosen for a change", () => {
  const users = [{ user_id: "ps", name: "P. Sharma", role: "analyst" as const, certificate: "registered" as const, active: true }];

  it("starts without the certificate chosen before, from a new user to an existing one and back", () => {
    expect(pickedUser(users, "ps")).toEqual({ user_id: "ps", name: "P. Sharma", role: "analyst", active: true, chain: [] });
    expect(pickedUser(users, "")).toEqual({ user_id: "", name: "", role: "", active: true, chain: [] });
  });

  it("draws an empty file field for each user chosen", () => {
    const view = drawn(() => ProposeForm({ users }));
    const [file] = all(view, (e) => e.type === "input" && e.props.type === "file");
    expect(file!.key).toBe("file of ");
  });
});

describe("C15: the menu and the top bar", () => {
  it("lead only to pages that are built", () => {
    for (const role of Object.keys(MENUS) as Role[]) {
      const built = role === "auditor" ? AUDITOR_SCREENS : SCREENS;
      // "User changes" of the Lab Manager has its own feature (F2.9).
      expect(entries(role).map((m) => m.page).filter((p) => !(p in built) && p !== "user-changes")).toEqual([]);
    }
  });

  it("lead to Help", () => {
    expect(html(<Layout me={me} active="dashboard"><p /></Layout>)).toContain(`href="${href("help")}"`);
    expect(html(<Layout me={me} active="dashboard" onSignOut={() => {}}><p /></Layout>)).toMatch(/Sign out<\/button><a href="#\/settings"/);
  });

  it("lead Back to the page that a case page belongs to", () => {
    expect(["#/case-items/7%2F2026", "#/return/7%2F2026", "#/receipt/7%2F2026", "#/incoming/7%2F2026", "#/cosign/4", "#/incoming", "#/help/x", ""].map(parentOf))
      .toEqual(["#/priority", "#/collect", "#/custody/7%2F2026", "#/incoming", "#/", null, null, null]);
  });

  it("keeps the return of items under the dashboard, where the items to collect are", () => {
    expect(html(<Layout me={me} active="dashboard"><p /></Layout>)).toContain("Items to collect");
  });
});

describe("C16: the case was signed", () => {
  it("tells the screen after the answer of the server, and not after a refusal", async () => {
    const click = async (ok: boolean) => {
      const onDone = vi.fn();
      const act = vi.fn(async () => ({ ok, message: "" }));
      const [view] = all(drawn(() => ActionButton({ act, onDone, signs: true, children: "Sign" })), () => true);
      view!.props.onClick({ currentTarget: field() });
      await vi.waitFor(() => expect(isSigning()).toBe(false));
      expect(act).toHaveBeenCalledOnce();
      return onDone;
    };
    expect(await click(true)).toHaveBeenCalledOnce();
    expect(await click(false)).not.toHaveBeenCalled();
  });

  it("takes away Save draft", () => {
    const save = async () => ({ ok: true, message: "" });
    expect(html(<SaveDraft signed={false} act={save} resetKey="" />)).toContain("Save draft");
    expect(html(<SaveDraft signed act={save} resetKey="" />)).toBe("");
  });

  it("is known to New case from its Sign button", () => {
    const onSigned = vi.fn();
    const view = drawn(() => Review({ details: EMPTY_DETAILS, items: [], docs: [], officer: "N", onEdit: noop, onSigned }));
    const [sign] = all(view, (e) => e.type === SignButton);
    expect(sign!.props.onDone).toBe(onSigned);
  });
});

describe("C17: the review step shows everything that is signed, in the officer's words", () => {
  const details = {
    ...EMPTY_DETAILS, case_ref: "318/2026", registered_on: "2026-12-08", priority_requested: "urgent" as const, priority_reason: "Threat",
    fir_no: "31", fir_date: "2026-12-01", due_date: "2027-02-05", due_reason: "Court", pending: "no" as const,
  };
  const item = {
    ...newItem("mobile", "A"), make: "Acme", model: "X1", colour: "Black", serial_no: "SN9", imei: "356", seal_no: "S-1", seized_by: "R. Sharma",
    seized_at: "2026-12-07T16:05", seized_place: "Flat 4", power: "not_applicable" as const, isolation: "shielded_bag" as const,
    battery: "40", damage: "Cracked", sim_present: "yes" as const, card_present: "no" as const, lock_held: true,
    photographs: [{ name: "front.jpg", size: 1, sha256: "dd".repeat(32) }],
  };
  const out = html(<Review details={details} items={[item]} docs={[letter, partA, { ...upload }]} officer="N" onEdit={noop} />);

  it("has every field of the case and of each item, with dates written out", () => {
    for (const words of [
      "Urgent. Threat", "No. 31, dated 01 Dec 2026", "08 Dec 2026", "05 Feb 2027. Court", "Black", "SN9", "356", "R. Sharma", "07 Dec 2026 16:05:00",
      "Flat 4", "Not applicable", "Shielded bag", "40%", "Cracked", "SIM card present", "Memory card present", "front.jpg", "Held, hidden",
    ]) expect(out).toContain(words);
    for (const raw of ["not_applicable", "shielded_bag", "urgent", "2026-12", "2027-02"]) expect(out).not.toContain(raw);
  });

  it("says the kind and item of each document", () => {
    expect(out).toContain("Request letter: letter.pdf");
    expect(out).toContain("Part A certificate of item A: part-a.pdf");
    expect(out).toContain("Uploaded file of item A: export.zip");
  });
});

describe("C18: a change of page", () => {
  it("is named in the title of the tab", () => {
    expect(tabTitle("Custody history", "Case Management System")).toBe("Custody history · Case Management System");
  });

  it("takes the focus to the new page, and not on the first one", () => {
    const focus = vi.fn();
    const doc = { getElementById: (id: string) => (id === "content" ? { focus } : null) };
    followPage(doc, null, "#/dashboard");
    followPage(doc, "#/dashboard", "#/dashboard");
    expect(focus).not.toHaveBeenCalled();
    followPage(doc, "#/dashboard", "#/custody");
    expect(focus).toHaveBeenCalledOnce();
  });
});

describe("C19: what is missing in an item", () => {
  const editor = (item: ReturnType<typeof newItem>, problems: string[]) =>
    html(<ItemEditor item={item} lock={noLock} partA={[]} set={noop} setLock={noop} addPartA={noop} onSave={noop} problems={problems} />);

  it("is named by its field", () => {
    expect(Object.keys(itemFieldProblems({ ...newItem("mobile", "A"), battery: "101" })).sort()).toEqual(
      ["battery", "isolation", "make", "model", "photographs", "power", "seal_no", "seized_at", "seized_by", "seized_place"]);
    expect(itemFieldProblems({ ...newItem("sim", "A"), seal_no: "S" })).not.toHaveProperty("seal_no");
  });

  it("is shown at that field once the officer has selected Save item", () => {
    const item = newItem("mobile", "A");
    expect(editor(item, [])).not.toContain("field-error");
    const page = editor(item, ["x"]);
    expect(page).toMatch(/Seal number<input[^>]*aria-invalid="true"[^>]*\/><span class="field-error">/);
    expect(page).toMatch(/Make<input[^>]*aria-invalid="true"/);
    expect(page.match(/class="field-error"/g)).toHaveLength(9);
  });
});

describe("C20: Refuse", () => {
  const content = btoa(JSON.stringify({ actor: "a", role: "io", id: "1", time: "2026-12-09T06:00:00Z", data: {} }));
  const item = { id: "w1", action: "record.corrected", case_ref: "318/2026", content, started_by: "A", expires_at: "2026-12-10T06:00:00Z", signers: [] };
  const buttons = () => all(drawn(() => CosignView({ item })), (e) => e.type === ActionButton);

  it("acts only after a question", async () => {
    const fetch = vi.fn(async () => new Response("{}", { headers: { "Content-Type": "application/json" } }));
    const confirm = vi.fn(() => false);
    vi.stubGlobal("fetch", fetch);
    vi.stubGlobal("window", { confirm });
    expect(await buttons()[1]!.props.act()).toMatchObject({ ok: false, message: "" });
    expect(confirm).toHaveBeenCalledOnce();
    expect(fetch).not.toHaveBeenCalled();
    confirm.mockReturnValue(true);
    expect(await buttons()[1]!.props.act()).toMatchObject({ ok: true });
    expect(fetch).toHaveBeenCalledOnce();
  });

  it("cannot be selected while Sign is waiting", async () => {
    const signing = held();
    expect(buttons()[1]!.props.disabled).toBe(true);
    await signing.answer();
    expect(buttons()[1]!.props.disabled).toBe(false);
  });
});

describe("C3: the signing buttons of the maintenance window and the time comparison", () => {
  const part = (tree: unknown, name: string) => all(tree as never, (e) => (e.type as { name?: string }).name === name)[0]!;
  const buttons = (draw: () => unknown) => all(drawn(draw as never), (e) => e.type === ActionButton);
  const inside = (el: ReturnType<typeof part>) => buttons(() => (el.type as (p: unknown) => unknown)(el.props));
  const open = { from: "2026-12-09T06:00:00Z", until: "2026-12-09T08:00:00Z", what: "", workers: "", versions: "", open: true, ended: "", closing: false, signers: ["a", "b"], content: "c" };

  it("keep the page from being changed while the signing program is open", () => {
    const found = [
      ...inside(part(drawn(() => MaintenanceView({ window: open, role: "lab_manager" })), "LabSignature")),
      ...buttons(() => MaintenancePageView({ window: open, windows: [] })),
      ...inside(part(drawn(() => MaintenancePageView({ window: null, windows: [] })), "NewWindow")),
      ...inside(part(drawn(() => ClockRecordsView({ missing: "", records: [] })), "NewComparison")),
    ];
    expect(found).toHaveLength(4);
    expect(found.map((b) => b.props.signs)).toEqual([true, true, true, true]);
  });
});

describe("C3: the refresh of a list", () => {
  it("reads nothing while something is signed, so the card that is signed stays", async () => {
    const read = vi.fn();
    const signing = held();
    refreshTick(true, 0, read, noop);
    expect(read).not.toHaveBeenCalled();
    await signing.answer();
    refreshTick(true, 0, read, noop);
    expect(read).toHaveBeenCalledOnce();
  });
});
