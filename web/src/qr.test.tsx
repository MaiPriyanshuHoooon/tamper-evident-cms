// F5.10 (Q24): the authenticator key is also shown as a QR code, drawn in the page itself.
import { renderToString } from "react-dom/server";
import qrcode from "qrcode-generator";
import { describe, expect, it } from "vitest";
import { FirstPasswordView, nextSetUp } from "./firstPassword";

const secret = "NMLK7ZBZX43IMPPEI4RB7VK3ZI6CS32K";
const uri = (key: string) => `otpauth://totp/CMS:u-sa?algorithm=SHA1&digits=6&issuer=CMS&period=30&secret=${key}`;
const shown = (key: string) =>
  renderToString(<FirstPasswordView state={{ stage: "authenticator", userId: "u-sa", setupId: "s", secret: key, otpauth: uri(key) }} />)
    .replaceAll("<!-- -->", "");

/** The dark modules of `text`, as the library alone lays them out, inside the quiet zone of 4. */
function modules(text: string): Set<string> {
  const code = qrcode(0, "M");
  code.addData(text);
  code.make();
  const dark = new Set<string>();
  for (let y = 0; y < code.getModuleCount(); y++)
    for (let x = 0; x < code.getModuleCount(); x++) if (code.isDark(y, x)) dark.add(`${x + 4} ${y + 4}`);
  return dark;
}
const drawn = (page: string) => new Set([...page.matchAll(/M(\d+ \d+)h1v1h-1z/g)].map((m) => m[1]!));

describe("the QR code of the authenticator key", () => {
  it("is drawn from the server's otpauth address, unchanged", () => {
    const page = shown(secret);
    expect(page).toContain('aria-label="QR code of your authenticator key"');
    expect(drawn(page)).toEqual(modules(uri(secret)));
    expect(drawn(shown("A".repeat(32)))).not.toEqual(drawn(page));
  });

  it("is part of the page: no picture is asked for, and the typed key stays", () => {
    const page = shown(secret);
    expect(page).not.toContain("<img");
    expect(page).not.toContain("url(");
    expect(page.replaceAll(" ", "")).toContain(secret.replaceAll(" ", ""));
    expect(page).toContain("NMLK 7ZBZ");
  });

  it("is gone when the page is left", () => {
    const left = nextSetUp({ stage: "authenticator", userId: "u-sa", setupId: "s", secret, otpauth: uri(secret) }, { type: "left" });
    expect(renderToString(<FirstPasswordView state={left} />)).not.toContain("QR code of your authenticator key");
  });
});
