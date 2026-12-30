// Attach reads the chosen file in the browser (ADR-063): the fingerprint of a file of any size, the progress, the
// stop, and the server's word on what arrived. Only fetch is faked.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { attachFile, readFingerprint, readingWords } from "./files";
import { fingerprint, Sha256 } from "./sha256";

// The platform's own SHA-256, which the one here must agree with.
const platform = async (all: BufferSource) => Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", all)), (b) => b.toString(16).padStart(2, "0")).join("");
const bytes = (n: number) => Uint8Array.from({ length: n }, (_, i) => (i * 31 + (i >> 8)) & 255);
const signal = () => new AbortController().signal;

let asked: string[] = [];
let stored = "";
beforeEach(() => {
  asked = [];
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    asked.push(`${init?.method ?? "GET"} ${url}`);
    return new Response(JSON.stringify(url === "/api/files" ? { sha256: stored, alg: "SHA-256" } : { id: "u" }), { headers: { "Content-Type": "application/json" } });
  });
});
afterEach(() => vi.unstubAllGlobals());

describe("the fingerprint", () => {
  it("is SHA-256 at every length around a block, in pieces of any size", async () => {
    expect(new Sha256().update(new TextEncoder().encode("abc")).digest()).toBe("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
    for (let n = 0; n <= 200; n++) {
      const all = bytes(n), want = await platform(all);
      for (const cut of [0, 1, 55, 64, 65, n]) {
        expect(new Sha256().update(all.subarray(0, cut)).update(all.subarray(cut)).digest(), `${n} bytes cut at ${cut}`).toBe(want);
      }
    }
  });

  it("is right beyond 512 MB, where the length needs more than 32 bits", () => {
    const piece = bytes(16 << 20), times = 33;
    const sum = new Sha256();
    for (let i = 0; i < times; i++) sum.update(piece);
    // The same bytes through `shasum -a 256`.
    expect(sum.digest()).toBe("cefbfab1bdb260b9e43f6404717d13e069c11a98251c4734002d3afa23577f46");
  }, 60_000);

  it("of a large file is made in pieces with its progress, and stops when the officer stops it", async () => {
    const all = bytes((9 << 20) + 5), file = new Blob([all]);
    const seen: number[] = [];
    expect(await fingerprint(file, signal(), (p) => seen.push(p.read))).toBe(await platform(all));
    expect(seen).toEqual([0, 2, 4, 6, 8].map((mb) => mb << 20));
    const officer = new AbortController();
    const stopped = fingerprint(file, officer.signal, () => officer.abort());
    await expect(stopped).rejects.toThrow();
  });
});

describe("Attach", () => {
  const file = new File(["abc"], "seizure list.pdf");
  const abc = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"; // FIPS 180-2 appendix B.1

  it("sends the file and gives its name, size and fingerprint, after one question that counts for the idle time", async () => {
    stored = abc;
    expect(await attachFile(file, signal())).toEqual({ name: "seizure list.pdf", size: 3, sha256: abc });
    expect(asked).toEqual(["GET /api/me", "POST /api/files"]);
  });

  it("refuses a file whose fingerprint on the server is another one", async () => {
    stored = "00".repeat(32);
    await expect(attachFile(file, signal())).rejects.toThrow("The server's fingerprint differs");
  });

  it("sends nothing of a forensic image", async () => {
    expect((await readFingerprint(file, signal())).sha256).toBe(abc);
    expect(asked).toEqual(["GET /api/me"]);
  });

  it("says so when the file cannot be read any more", async () => {
    const gone = new File(["abc"], "a.pdf");
    gone.arrayBuffer = () => Promise.reject(new DOMException("changed", "NotReadableError"));
    await expect(attachFile(gone, signal())).rejects.toThrow("Choose it again");
    expect(asked).toEqual(["GET /api/me"]);
  });

  it("says the same when the file goes between the fingerprint and the sending, and sends nothing", async () => {
    const gone = new File(["abc"], "a.pdf");
    gone.slice = () => Object.assign(new Blob(["abc"]), { arrayBuffer: () => Promise.reject(new DOMException("changed", "NotReadableError")) });
    await expect(attachFile(gone, signal())).rejects.toThrow("Choose it again");
    expect(asked).toEqual(["GET /api/me"]);
  });

  it("is shown in plain words", () => {
    expect(readingWords({ read: 2 * 1024 ** 2, of: 500 * 1024 ** 3 })).toBe("Reading the file: 2.0 MB of 500.0 GB.");
    expect(readingWords(null)).toBe("Reading the file.");
  });
});
