// Behind the sign-in card: the Merkle tree of the ledger, seen from its root. A sweep lights the leaves; each lit
// leaf sends a pulse to the root, as a record does. Only a picture: the letters are made up and say nothing of the system.
import { useEffect, useRef } from "react";
import { reducedMotion } from "./motion";

const LEVELS = 6; // 64 leaves
const LEAVES = 2 ** LEVELS;
const TURN = Math.PI * 2;
const SWEEP_MS = 15000;
const PULSE_MS = 1500;
const FADE_MS = 3200;

/** The nodes from a leaf to the root: [level, index], the leaf first. */
export const pathToRoot = (leaf: number): [number, number][] => Array.from({ length: LEVELS + 1 }, (_, i) => [LEVELS - i, leaf >> i]);

const angle = (level: number, index: number) => ((index + 0.5) / 2 ** level) * TURN;
const letters = () => Math.floor(Math.random() * 0xffffff).toString(16).padStart(6, "0");

export function TreeBackdrop() {
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const c = canvas.current!;
    const g = c.getContext("2d");
    if (!g) return;
    const still = reducedMotion();
    // The colours are read when the theme changes, not at every frame.
    let ink = "", accent = "";
    const colours = () => {
      const s = getComputedStyle(document.documentElement);
      ink = s.getPropertyValue("--text-3").trim();
      accent = s.getPropertyValue("--accent").trim();
    };
    colours();

    let w = 0, h = 0, R = 0;
    let tree = new Path2D();
    const at = (level: number, index: number): [number, number] => {
      const r = (level / LEVELS) * R, a = angle(level, index);
      return [w / 2 + Math.cos(a) * r, h / 2 + Math.sin(a) * r];
    };
    const size = () => {
      const d = Math.min(2, devicePixelRatio);
      w = c.clientWidth;
      h = c.clientHeight;
      R = Math.hypot(w, h) * 0.44;
      c.width = Math.round(w * d);
      c.height = Math.round(h * d);
      g.setTransform(d, 0, 0, d, 0, 0);
      tree = new Path2D();
      for (let level = 1; level <= LEVELS; level++) {
        for (let i = 0; i < 2 ** level; i++) {
          tree.moveTo(...at(level, i));
          tree.lineTo(...at(level - 1, i >> 1));
        }
      }
    };
    size();

    const lit = new Float64Array(LEAVES).fill(-Infinity);
    const words = Array.from({ length: LEAVES }, letters);
    let pulses: { leaf: number; start: number }[] = [];
    let near = -1, last = -1, frame = 0;
    const light = (leaf: number, now: number) => {
      lit[leaf] = now;
      words[leaf] = letters();
      pulses.push({ leaf, start: now });
    };
    const dot = (level: number, index: number, r: number) => {
      const [x, y] = at(level, index);
      g.beginPath();
      g.arc(x, y, r, 0, TURN);
      g.fill();
    };

    const draw = (now: number) => {
      g.clearRect(0, 0, w, h);
      g.lineWidth = 1;
      g.strokeStyle = ink;
      g.globalAlpha = 0.24;
      g.stroke(tree);
      g.globalAlpha = 0.09;
      for (let level = 1; level <= LEVELS; level++) {
        g.beginPath();
        g.arc(w / 2, h / 2, (level / LEVELS) * R, 0, TURN);
        g.stroke();
      }
      g.fillStyle = ink;
      g.globalAlpha = 0.5;
      for (let level = 1; level <= LEVELS; level++) for (let i = 0; i < 2 ** level; i++) dot(level, i, level === LEVELS ? 2 : 2.6);

      const sweep = still ? 0.9 : ((now % SWEEP_MS) / SWEEP_MS) * TURN;
      const cone = g.createConicGradient(sweep - 0.8, w / 2, h / 2);
      cone.addColorStop(0, "transparent");
      cone.addColorStop(0.8 / TURN, accent);
      cone.addColorStop(0.8 / TURN + 0.0005, "transparent");
      g.globalAlpha = 0.1;
      g.fillStyle = cone;
      g.beginPath();
      g.arc(w / 2, h / 2, R, 0, TURN);
      g.fill();

      const under = Math.floor((sweep / TURN) * LEAVES);
      if (under !== last && !still) light(under, now);
      last = under;

      g.fillStyle = accent;
      g.font = "10.5px ui-monospace, Menlo, monospace";
      g.textBaseline = "middle";
      for (let i = 0; i < LEAVES; i++) {
        const left = 1 - (now - lit[i]!) / FADE_MS;
        if (left <= 0) continue;
        g.globalAlpha = left;
        dot(LEVELS, i, 2 + 1.6 * left);
        const [x, y] = at(LEVELS, i);
        const right = x > w / 2;
        g.textAlign = right ? "left" : "right";
        g.globalAlpha = left * 0.75;
        g.fillText(words[i]!, x + (right ? 9 : -9), y);
      }

      pulses = pulses.filter((p) => now - p.start < PULSE_MS);
      for (const p of pulses) {
        const along = Math.max(0, (now - p.start) / PULSE_MS) * LEVELS; // a key press may be later than the time of the frame
        const step = Math.min(LEVELS - 1, Math.floor(along)), part = along - step;
        const path = pathToRoot(p.leaf);
        const [x1, y1] = at(...path[step]!), [x2, y2] = at(...path[step + 1]!);
        const x = x1 + (x2 - x1) * part, y = y1 + (y2 - y1) * part;
        g.strokeStyle = accent;
        g.lineWidth = 1.6;
        g.globalAlpha = 0.65;
        g.beginPath();
        g.moveTo(x1, y1);
        g.lineTo(x, y);
        g.stroke();
        g.globalAlpha = 0.95;
        g.beginPath();
        g.arc(x, y, 2.6, 0, TURN);
        g.fill();
      }

      // The leaf nearest to the pointer shows its way to the root: its proof.
      if (near >= 0) {
        const path = pathToRoot(near);
        g.strokeStyle = accent;
        g.lineWidth = 1.6;
        g.globalAlpha = 0.6;
        g.beginPath();
        path.forEach((n, i) => (i ? g.lineTo(...at(...n)) : g.moveTo(...at(...n))));
        g.stroke();
        for (const n of path) dot(...n, 3.2);
      }
      g.globalAlpha = 1;
    };

    const again = () => draw(performance.now());
    const loop = (now: number) => {
      frame = requestAnimationFrame(loop);
      draw(now);
    };
    const changed = () => {
      size();
      if (still) again();
    };
    const move = (e: PointerEvent) => {
      const box = c.getBoundingClientRect();
      const turn = Math.atan2(e.clientY - box.top - h / 2, e.clientX - box.left - w / 2);
      near = Math.floor((((turn + TURN) % TURN) / TURN) * LEAVES) % LEAVES;
    };
    const key = () => light(Math.floor(Math.random() * LEAVES), performance.now());
    const theme = new MutationObserver(() => {
      colours();
      if (still) again();
    });
    theme.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    addEventListener("resize", changed);
    if (still) again();
    else {
      document.addEventListener("pointermove", move);
      document.addEventListener("keydown", key);
      frame = requestAnimationFrame(loop);
    }
    return () => {
      cancelAnimationFrame(frame);
      theme.disconnect();
      removeEventListener("resize", changed);
      document.removeEventListener("pointermove", move);
      document.removeEventListener("keydown", key);
    };
  }, []);
  return <canvas ref={canvas} className="backdrop" aria-hidden="true" />;
}
