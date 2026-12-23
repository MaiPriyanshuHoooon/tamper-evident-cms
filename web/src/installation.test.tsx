// F5.6: the screen of installation (D-9, FR-ADM-04; installation guide §11.1
// and §11.2; SDS §11). The answers below were taken from the real endpoints of
// server/internal/api/setup.go with the officers of its tests, on 2026-12-23.
//
// Under test, in ./installation:
//   installationOpen() -> Promise<boolean>        false whenever it cannot be told
//   InstallationView({ state, certificateRead?, finished?, message? })
//     The six steps are the first <ol>; the step to do now has aria-current="step".
//   readCertificate(signal) -> chain             reads the new officer's certificate (step 3)
//   signStep(state, { userId?, name?, chain? }, signal) -> { ok, message, next? }
//     signs the step that `state` asks for; `next` is the state read afterwards.
//     `chain` is the certificate read for step 3; steps 1 and 2 read their own.
import { renderToString } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { endSitting, pair, sign, SignerError } from "./signer";
import { installationOpen, InstallationView, readCertificate, signStep } from "./installation";

vi.mock("./signer", async (actual) => ({
  ...(await actual<typeof import("./signer")>()),
  hasSitting: () => false,
  pair: vi.fn(),
  sign: vi.fn(),
  endSitting: vi.fn(),
}));

const html = (el: React.ReactElement) => renderToString(el).replaceAll("<!-- -->", "");
const text = (s: string) => s.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ");
const signal = () => new AbortController().signal;

// ---- the real answers of GET /api/setup/installation, after each step

const sa = { user_id: "u-sa", name: "Meera Nair", role: "super_admin" as const, cert_sha256: "640abe7c99917cb8a4c11727fa7c2ec5ae7b9887a20cda6824a6207e017550c7" };
const lm = { user_id: "u-lm", name: "Arjun Rao", role: "lab_manager" as const, cert_sha256: "04d823491e7c1228a531b78df78040b5211f4749178a5395d4715e0074467854" };
const au = { user_id: "u-au", name: "Kavita Iyer", role: "auditor" as const, cert_sha256: "70efb3d85e873c29e20d8765c55fc56f1079cfa59b15ab4f743604dd69e1bf07" };
const pSA = { ...sa, id: "496cda8c41488b296ef2f27f642e06ff", proposer: "u-sa" };
const pLM = { ...lm, id: "fea1922850c64e15add6b6a6230e1331", proposer: "u-lm" };
const pAU = { ...au, id: "c9fdb2e8be8d8820068c25e9ef5699fa", proposer: "u-sa" };

const open = [
  { open: true as const, users: [], proposals: [] },
  { open: true as const, users: [], proposals: [pSA] },
  { open: true as const, users: [], proposals: [pSA, pLM] },
  { open: true as const, users: [], proposals: [pSA, pLM, pAU] },
  { open: true as const, users: [au], proposals: [pSA, pLM] },
  { open: true as const, users: [au, sa], proposals: [pLM] },
];
const closed = { open: false as const };

// ---- the server and the signing program

let log: string[] = [];
let sent: { path: string; body: unknown }[] = [];
let token = "SA"; // whose token is in the computer

beforeEach(() => {
  log = [];
  sent = [];
  token = "SA";
  vi.mocked(pair).mockReset().mockImplementation(async () => {
    log.push("pair");
    return { chain: [`CERT-${token}`], signature: "PAIRSIG" };
  });
  vi.mocked(sign).mockReset().mockImplementation(async (contents) => {
    log.push("sign");
    return { chain: [`CERT-${token}`], signatures: contents.map(() => `SIG-${token}`) };
  });
  vi.mocked(endSitting).mockReset().mockImplementation(async () => {
    log.push("end");
  });
});
afterEach(() => vi.unstubAllGlobals());

type Answer = [status: number, body?: unknown];
function server(answers: Record<string, Answer>) {
  vi.stubGlobal("fetch", async (path: string, init: RequestInit) => {
    const call = `${init.method ?? "GET"} ${path}`;
    log.push(call);
    sent.push({ path, body: init.body ? JSON.parse(init.body as string) : undefined });
    const [status, body] = answers[call] ?? [404, "404 page not found\n"];
    const json = typeof body === "object";
    return new Response(status === 204 ? null : json ? JSON.stringify(body) : (body as string), {
      status,
      headers: { "Content-Type": json ? "application/json" : "text/plain" },
    });
  });
}

const CHALLENGE = "POST /api/setup/challenge";
const PREPARE = "POST /api/setup/installation/prepare";
const COMMIT = "POST /api/setup/installation/commit";
const STATE = "GET /api/setup/installation";
const good = (next: object = open[1]!): Record<string, Answer> => ({
  [CHALLENGE]: [200, { id: "ch1", challenge: "Q0hBTExFTkdF" }],
  [PREPARE]: [200, { id: "step1", content: "Q09OVEVOVA==" }],
  [COMMIT]: [200, { block: 1 }],
  [STATE]: [200, next],
});
const body = (path: string) => sent.find((s) => s.path === path)?.body;
const calls = () => log.filter((c) => c !== "end");

// ---- what the screen shows

const steps = (out: string) => [...(/<ol[^>]*>(.*?)<\/ol>/s.exec(out)?.[1] ?? "").matchAll(/<li([^>]*)>(.*?)<\/li>/gs)].map((m) => ({ now: m[1]!.includes('aria-current="step"'), words: text(m[2]!) }));
const buttons = (out: string) => [...out.matchAll(/<button[^>]*>(.*?)<\/button>/gs)].map((m) => text(m[1]!));
const inputs = (out: string) => [...out.matchAll(/<input[^>]*name="([^"]+)"/g)].map((m) => m[1]);

describe("the steps of installation", () => {
  it("lists the six steps in the order of the guide, each with who signs it", () => {
    const got = steps(html(<InstallationView state={open[0]!} />));
    const want = [
      [/Super Admin/, /propos/i],
      [/Lab Manager/, /propos/i],
      [/Super Admin/, /propos/i, /Auditor/],
      [/Lab Manager/, /confirm/i, /Auditor/],
      [/Auditor/, /confirm/i, /Super Admin/],
      [/Auditor/, /confirm/i, /Lab Manager/],
    ];
    expect(got).toHaveLength(6);
    want.forEach((patterns, i) => patterns.forEach((p) => expect(got[i]!.words, `step ${i + 1}`).toMatch(p)));
  });

  it.each([0, 1, 2, 3, 4, 5])("goes on where it stopped: after %i finished steps the next one is marked", (done) => {
    const got = steps(html(<InstallationView state={open[done]!} />));
    expect(got.map((s) => s.now)).toEqual([0, 1, 2, 3, 4, 5].map((i) => i === done));
  });

  it.each([0, 1])("step %#: asks for the officer's own user ID and name, and signs", (done) => {
    const out = html(<InstallationView state={open[done]!} />);
    expect(inputs(out)).toEqual(["user_id", "name"]);
    expect(buttons(out).join(" ")).toMatch(/sign/i);
  });

  it("step 3 reads the Auditor's certificate with the Auditor's token before the Super Admin can sign", () => {
    const before = html(<InstallationView state={open[2]!} />);
    expect(buttons(before).join(" ")).toMatch(/certificate/i);
    expect(buttons(before).join(" ")).not.toMatch(/\bsign\b/i);
    expect(text(before)).toMatch(/Auditor('|&#x27;|’)s (DSC )?token/i);

    const after = html(<InstallationView state={open[2]!} certificateRead />);
    expect(buttons(after).join(" ")).toMatch(/\bsign\b/i);
    expect(text(after)).toMatch(/Super Admin('|&#x27;|’)s (DSC )?token/i);
  });

  it.each([3, 4, 5])("after %i steps: a confirmation is signed, and nothing is typed", (done) => {
    const out = html(<InstallationView state={open[done]!} />);
    expect(inputs(out)).toEqual([]);
    expect(buttons(out).join(" ")).toMatch(/sign/i);
  });

  it("shows every record with its certificate fingerprint, and the one-time ID of each open proposal", () => {
    // The people compare these before they sign (guide §11.1).
    const out = html(<InstallationView state={open[4]!} />);
    for (const words of [au, pSA, pLM].flatMap((r) => [r.user_id, r.name, r.cert_sha256])) expect(out).toContain(words);
    for (const words of [pSA.id, pLM.id, "Super Admin", "Lab Manager", "Auditor"]) expect(out).toContain(words);
  });

  it("shows the refusal it is given", () => {
    const out = html(<InstallationView state={open[0]!} message="refused: block 3: installation already named u-sa" />);
    expect(out).toContain('role="alert"');
    expect(out).toContain("installation already named u-sa");
  });
});

describe("installation that is finished", () => {
  it("shows no step, no field, no record and nothing to sign, only the way to sign in", () => {
    const out = html(<InstallationView state={closed} />);
    expect(out).not.toContain("<ol");
    expect(out).not.toContain("<input");
    expect(out).not.toContain("<button");
    expect(out).not.toMatch(/fingerprint|Super Admin|proposal/i);
    expect(out).toContain('href="#/"');
  });

  it("after the last step says so and leads each officer to the first password", () => {
    const out = html(<InstallationView state={closed} finished />);
    expect(text(out)).toMatch(/installation (is |has )?(finished|ended|complete)/i);
    expect(out).toContain('href="#/first-password"');
    expect(out).not.toContain("<button");
  });

  it("is offered on the sign-in page only while the server says it is open", async () => {
    server({ [STATE]: [200, open[0]] });
    expect(await installationOpen()).toBe(true);
    server({ [STATE]: [200, closed] });
    expect(await installationOpen()).toBe(false);
  });

  it("is not offered when the server cannot say", async () => {
    server({});
    expect(await installationOpen()).toBe(false);
    server({ [STATE]: [500, "Internal Server Error\n"] });
    expect(await installationOpen()).toBe(false);
    vi.stubGlobal("fetch", async () => {
      throw new TypeError("Failed to fetch");
    });
    expect(await installationOpen()).toBe(false);
  });
});

describe("signing a step", () => {
  it("step 3, reading the certificate: only the token is used, and it is locked afterwards", async () => {
    server(good());
    token = "AU";
    expect(await readCertificate(signal())).toEqual(["CERT-AU"]);
    expect(calls()).toEqual([CHALLENGE, "pair"]);
    expect(vi.mocked(pair).mock.calls[0]?.[0]).toBe("Q0hBTExFTkdF");
    expect(log.lastIndexOf("end")).toBeGreaterThan(log.indexOf("pair"));
  });

  it.each([
    [0, sa, "SA"],
    [1, lm, "LM"],
  ])("step %#: the officer proposes the own record with the own certificate", async (done, who, holder) => {
    server(good(open[done + 1]!));
    token = holder;
    const outcome = await signStep(open[done]!, { userId: ` ${who.user_id} `, name: ` ${who.name} ` }, signal());
    expect(outcome.ok).toBe(true);
    expect(outcome.next).toEqual(open[done + 1]);
    expect(calls()).toEqual([CHALLENGE, "pair", PREPARE, "sign", COMMIT, STATE]);
    expect(body("/api/setup/installation/prepare")).toEqual({
      action: "user.proposed", actor: who.user_id, role: who.role,
      record: { user_id: who.user_id, name: who.name, role: who.role, chain: [`CERT-${holder}`] },
    });
    expect(vi.mocked(sign).mock.calls[0]?.[0]).toEqual(["Q09OVEVOVA=="]);
    expect(body("/api/setup/installation/commit")).toEqual({ id: "step1", chain: [`CERT-${holder}`], signature: `SIG-${holder}` });
    // The next officer uses the same computer.
    expect(log.lastIndexOf("end")).toBeGreaterThan(log.indexOf("sign"));
  });

  it("step 3: the Super Admin signs a proposal that carries the Auditor's certificate", async () => {
    server(good(open[3]));
    const outcome = await signStep(open[2]!, { userId: "u-au", name: "Kavita Iyer", chain: ["CERT-AU"] }, signal());
    expect(outcome.ok).toBe(true);
    expect(body("/api/setup/installation/prepare")).toEqual({
      action: "user.proposed", actor: "u-sa", role: "super_admin",
      record: { user_id: "u-au", name: "Kavita Iyer", role: "auditor", chain: ["CERT-AU"] },
    });
    expect(body("/api/setup/installation/commit")).toEqual({ id: "step1", chain: ["CERT-SA"], signature: "SIG-SA" });
  });

  it("step 3: without the Auditor's certificate nothing is asked of anybody", async () => {
    server(good());
    const outcome = await signStep(open[2]!, { userId: "u-au", name: "Kavita Iyer" }, signal());
    expect(outcome.ok).toBe(false);
    expect(calls()).toEqual([]);
  });

  it.each([
    [3, "u-lm", "lab_manager", pAU.id, "LM"],
    [4, "u-au", "auditor", pSA.id, "AU"],
    [5, "u-au", "auditor", pLM.id, "AU"],
  ])("after %i steps: %s confirms the right proposal", async (done, actor, role, proposal, holder) => {
    server(good(done === 5 ? closed : open[done + 1]!));
    token = holder;
    const outcome = await signStep(open[done]!, {}, signal());
    expect(outcome.ok).toBe(true);
    expect(body("/api/setup/installation/prepare")).toEqual({ action: "user.confirmed", actor, role, proposal });
    expect(calls()).toEqual([CHALLENGE, "pair", PREPARE, "sign", COMMIT, STATE]);
    expect(outcome.next).toEqual(done === 5 ? closed : open[done + 1]);
    expect(log.lastIndexOf("end")).toBeGreaterThan(log.indexOf("sign"));
  });
});

describe("a refused step", () => {
  const step1 = { userId: "u-sa", name: "Meera Nair" };
  const notAccepted = "the certificate is not accepted: it must be an officer's signing certificate of an installed root, within its dates and not cancelled";

  it.each([
    ["the rules", COMMIT, 422, "refused: block 3: installation already named u-sa\n", /installation already named u-sa/],
    ["a late signature", COMMIT, 400, "this step has expired or was already sent; prepare it again\n", /expired.*prepare it again/],
    ["a certificate", PREPARE, 422, `${notAccepted}\n`, /certificate is not accepted.*not cancelled/],
    ["an installation that has ended", PREPARE, 409, "installation has ended\n", /installation has ended/],
  ])("says the server's words for %s, and locks the token", async (_, at, status, words, want) => {
    server({ ...good(), [at]: [status, words] });
    const outcome = await signStep(open[0]!, step1, signal());
    expect(outcome.ok).toBe(false);
    expect(outcome.message).toMatch(want);
    if (at === PREPARE) expect(vi.mocked(sign)).not.toHaveBeenCalled();
    expect(log.lastIndexOf("end")).toBeGreaterThan(log.indexOf("pair"));
  });

  it("saves nothing when the officer cancels in the signing program", async () => {
    server(good());
    vi.mocked(sign).mockRejectedValue(new SignerError("cancelled", "You cancelled in the signing program. Nothing was done."));
    const outcome = await signStep(open[0]!, step1, signal());
    expect(outcome).toMatchObject({ ok: false, message: "You cancelled in the signing program. Nothing was done." });
    expect(log).not.toContain(COMMIT);
    expect(log).toContain("end");
  });

  it("warns that the token may still be unlocked when it could not be locked", async () => {
    server(good());
    vi.mocked(endSitting).mockRejectedValue(new SignerError("failed", "The signing program reported an error."));
    const outcome = await signStep(open[0]!, step1, signal());
    expect(outcome.message).toMatch(/Remove (your|the) DSC token/);
  });
});
