// A QR code drawn as an SVG in the page (ADR-044). The text goes nowhere else: no picture is asked for.
import qrcode from "qrcode-generator";

/** The empty border a reader needs around the code, in modules. */
const QUIET = 4;

export function QrCode({ text, label }: { text: string; label: string }) {
  const code = qrcode(0, "M"); // 0: the smallest size that holds the text
  code.addData(text);
  code.make();
  const count = code.getModuleCount();
  let dark = "";
  for (let y = 0; y < count; y++) {
    for (let x = 0; x < count; x++) if (code.isDark(y, x)) dark += `M${x + QUIET} ${y + QUIET}h1v1h-1z`;
  }
  // Black on white whatever the page looks like: readers need the contrast.
  return (
    <svg className="qr" role="img" aria-label={label} viewBox={`0 0 ${count + 2 * QUIET} ${count + 2 * QUIET}`} shapeRendering="crispEdges">
      <rect width="100%" height="100%" fill="#fff" />
      <path d={dark} fill="#000" />
    </svg>
  );
}
