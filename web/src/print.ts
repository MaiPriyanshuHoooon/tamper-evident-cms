// A made-up fingerprint for the picture behind the sign-in card. It is grown as test prints are made: the cores and
// deltas say which way the ridges run, then noise is filtered along that way until ridges and forks appear.

export const WIDE = 220, HIGH = 280;
export const POINTS = 110_000;
/** Six places that the card does not cover, from the middle of the print, in parts of its width. */
export const SPOTS: [number, number][] = [[-0.35, 0.27], [0.34, 0.28], [-0.42, 0.01], [0.415, 0.03], [-0.36, -0.26], [0.36, -0.25]];
/** The side of the square of ridges that a code is made of. */
export const SIDE = 26;

type Place = [number, number];
export type Kind = "whorl" | "loop" | "arch" | "twin";
export const KINDS: Kind[] = ["whorl", "loop", "arch", "twin"];
/** The cores and the deltas; an arch has none. */
const CENTRES: Record<Kind, [Place[], Place[]] | null> = {
  whorl: [[[0, 0.2], [0, -0.06]], [[-0.55, -0.6], [0.55, -0.6]]],
  loop: [[[0.02, 0.12]], [[0.42, -0.52]]],
  arch: null,
  twin: [[[-0.13, 0.16], [0.13, -0.12]], [[-0.55, -0.62], [0.6, -0.5]]],
};

/** Chance that is the same each time, so that a print, and its codes, stay the same. */
export const seeded = (s: number) => () => {
  s = (s + 0x6d2b79f5) | 0;
  let t = Math.imul(s ^ (s >>> 15), 1 | s);
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
};
export const ease = (x: number) => (x <= 0 ? 0 : x >= 1 ? 1 : x * x * (3 - 2 * x));

const REACH = 6, WAYS = 24, RIDGE = 8.6; // the filter: its half size, its directions, the distance of two ridges

/** For each direction, the points of the filter that count: their distance in the row of pixels, and their weight. */
function filters(row: number): [Int32Array, Float32Array][] {
  return Array.from({ length: WAYS }, (_, way) => {
    const turn = (way / WAYS) * Math.PI;
    const all: [number, number][] = [];
    for (let y = -REACH; y <= REACH; y++) {
      for (let x = -REACH; x <= REACH; x++) {
        const across = y * Math.cos(turn) - x * Math.sin(turn);
        all.push([y * row + x, Math.cos((2 * Math.PI * across) / RIDGE) * Math.exp(-(x * x + y * y) / 14)]);
      }
    }
    const mean = all.reduce((sum, [, v]) => sum + v, 0) / all.length;
    const size = all.reduce((sum, [, v]) => sum + Math.abs(v - mean), 0);
    const used = all.map(([at, v]) => [at, ((v - mean) * 6) / size] as const).filter(([, v]) => Math.abs(v) > 0.012);
    return [Int32Array.from(used, ([at]) => at), Float32Array.from(used, ([, v]) => v)];
  });
}

/** Which way the ridges run at a place: the angles to the cores less those to the deltas, halved. */
function direction(kind: Kind, x: number, y: number): number {
  const centres = CENTRES[kind];
  if (!centres) return Math.atan(1.5 * Math.sin(x * 3.3) * Math.exp(-((y + 0.05) ** 2) * 3));
  const angles = (list: Place[]) => list.reduce((sum, [a, b]) => sum + Math.atan2(y - b, x - a), 0);
  return (angles(centres[1]) - angles(centres[0])) / 2;
}

/** The height of the ridges, from -1 to 1, row by row. */
export function grow(kind: Kind): Float32Array {
  const row = WIDE + 2 * REACH, chance = seeded(977 * (KINDS.indexOf(kind) + 1) + 31 * kind.length);
  let from = Float32Array.from({ length: row * (HIGH + 2 * REACH) }, () => chance() * 2 - 1);
  let to = new Float32Array(from.length);
  const ways = filters(row);
  const way = new Uint8Array(WIDE * HIGH);
  for (let y = 0; y < HIGH; y++) {
    for (let x = 0; x < WIDE; x++) {
      const turn = direction(kind, (x / WIDE - 0.5) * 1.55, (0.5 - y / HIGH) * 1.97);
      way[y * WIDE + x] = ((Math.round((turn / Math.PI) * WAYS) % WAYS) + WAYS) % WAYS;
    }
  }
  for (let round = 0; round < 5; round++) {
    for (let y = 0; y < HIGH; y++) {
      for (let x = 0; x < WIDE; x++) {
        const [at, weight] = ways[way[y * WIDE + x]!]!, here = (y + REACH) * row + x + REACH;
        let sum = 0;
        for (let i = 0; i < at.length; i++) sum += weight[i]! * from[here + at[i]!]!;
        to[here] = round === 4 ? Math.tanh(sum * 0.55) : Math.max(-1, Math.min(1, round === 3 ? sum * 0.42 : sum));
      }
    }
    [from, to] = [to, from];
  }
  const out = new Float32Array(WIDE * HIGH);
  for (let y = 0; y < HIGH; y++) out.set(from.subarray((y + REACH) * row + REACH, (y + REACH) * row + REACH + WIDE), y * WIDE);
  return out;
}

/** 1 inside the oval of the finger, 0 outside, and between them at its edge. */
function inside(x: number, y: number): number {
  const X = (x / WIDE - 0.5) * 2.08, Y = (y / HIGH - 0.5) * 2.06;
  return ease((1 - Math.hypot(X, Y) - 0.03 * Math.sin(Math.atan2(Y, X) * 5 + 1)) / 0.1);
}

/**
 * The points on the ridges: x, y in parts of the width, and a number of its own. They are sorted by place, so that
 * point n of one print stands near point n of the next, and the wave moves it only a little.
 */
export function pointsOf(ridges: Float32Array): Float32Array<ArrayBuffer> {
  const chance = seeded(5), across = 40, down = 50;
  const fields: number[][] = Array.from({ length: across * down }, () => []);
  for (let n = 0; n < POINTS; ) {
    const x = chance() * WIDE, y = chance() * HIGH;
    if (ridges[(y | 0) * WIDE + (x | 0)]! <= 0.15 || chance() >= inside(x, y)) continue;
    fields[Math.floor((x / WIDE) * across) * down + Math.floor((y / HIGH) * down)]!.push(x / WIDE - 0.5, (0.5 - y / HIGH) * (HIGH / WIDE));
    n++;
  }
  const out = new Float32Array(POINTS * 3);
  let n = 0;
  for (const field of fields) for (let i = 0; i < field.length; i += 2) out.set([field[i]!, field[i + 1]!, ((n * 7919) % 9973) / 9973], 3 * n++);
  return out;
}

/** The ridges in the square around a place, as bytes: what its code is made of. */
export function squareAt(ridges: Float32Array, [x, y]: Place): Uint8Array<ArrayBuffer> {
  const left = Math.round((x + 0.5) * WIDE - SIDE / 2), top = Math.round((0.5 - (y * WIDE) / HIGH) * HIGH - SIDE / 2);
  const clamp = (v: number, most: number) => Math.max(0, Math.min(most, v));
  return Uint8Array.from({ length: SIDE * SIDE }, (_, i) =>
    clamp((ridges[clamp(top + Math.floor(i / SIDE), HIGH - 1) * WIDE + clamp(left + (i % SIDE), WIDE - 1)]! * 0.5 + 0.5) * 255, 255));
}
