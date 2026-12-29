// Behind the sign-in card: a fingerprint of 110,000 points. Six places show their code, the SHA-256 of the ridges there.
// A wave goes through the print and leaves the next one behind it, with new codes: another print, another code.
// Only a picture: the prints are made up (print.ts), and it says nothing of the system.
import { useEffect, useRef } from "react";
import { reducedMotion } from "./motion";
import { ease, KINDS, POINTS, SIDE, SPOTS, WIDE } from "./print";
import type { Print } from "./print.worker";

const TURN_S = 20; // one print, from its rest to the next
const REST_S = 6.5;
const SIZE = 1.62, ZOOM = 4.1, FAR = 2.6; // the print, the view and its distance
/** With this many slow pictures in a row the computer cannot do it, and the picture stands still. */
const SLOW_MS = 70, SLOW_MANY = 25;

const VERTEX = `#version 300 es
precision highp float;
in vec3 a;in vec3 b;uniform vec2 view;uniform float t,wave,dot;out float glow;
float bell(float u){return sin(u*3.14159);}
vec2 turn(vec2 p,float a){return vec2(cos(a)*p.x+sin(a)*p.y,cos(a)*p.y-sin(a)*p.x);}
void main(){
  vec3 r=fract(sin(vec3(0.,1.7,3.1)+a.z*97.*vec3(12.9898,78.233,37.719))*43758.5453);
  float u=smoothstep(0.,1.,(wave-(a.x+b.x)*${SIZE / 2})/.55),up=bell(u);
  vec3 q=vec3(mix(a.xy,b.xy,u)*${SIZE},0.);
  q+=up*vec3(-.12*r.z,(r.y-.5)*.34,.35+.5*r.x);
  float swell=(1.-up)*.04*sin(length(q.xy)*8.-t*.8);q.z+=swell;
  glow=max(up,smoothstep(.028,.04,swell)*.8);
  q.xz=turn(q.xz,.4*sin(t*.17));q.yz=turn(q.yz,.17*sin(t*.12));
  float w=${FAR}-q.z;gl_Position=vec4(q.xy*view,0.,w);gl_PointSize=dot*4.4/w;
}`;
const FRAGMENT = `#version 300 es
precision highp float;
uniform vec3 ink,accent;in float glow;out vec4 o;
void main(){float a=smoothstep(.5,.25,length(gl_PointCoord-.5))*.8;o=vec4(mix(ink,accent,clamp(glow,0.,1.))*a,a);}`;

/** Where the wave stands `s` seconds after a print came to rest, across the print. */
const waveAt = (s: number) => (Math.max(0, s - REST_S) / (TURN_S - REST_S)) * 2.9 - 1.35;

/** How far the code of a place has come, from 0 to 1, and whether it is already the code of the next print. */
export function codeAt(s: number, x: number, first: boolean): { shown: number; next: boolean } {
  const past = (waveAt(s) - x * SIZE) / 0.55; // 0: the wave reaches the place; 1: it has passed
  const part = (v: number) => Math.max(0, Math.min(1, v));
  if (past > 1.05) return { shown: part((past - 1.05) * 2), next: true };
  return { shown: Math.min(part((-0.15 - past) * 2.5), first ? part((s - 0.6) / 1.6) : 1), next: false };
}

const rgb = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255) as [number, number, number];

function program(gl: WebGL2RenderingContext): WebGLProgram | null {
  const p = gl.createProgram();
  for (const [type, source] of [[gl.VERTEX_SHADER, VERTEX], [gl.FRAGMENT_SHADER, FRAGMENT]] as const) {
    const s = gl.createShader(type)!;
    gl.shaderSource(s, source);
    gl.compileShader(s);
    gl.attachShader(p, s);
  }
  gl.linkProgram(p);
  return gl.getProgramParameter(p, gl.LINK_STATUS) ? p : null;
}

/** Draws in `box` until the function that it gives back is called. */
function start(box: HTMLDivElement): (() => void) | undefined {
  const [three, flat] = box.querySelectorAll("canvas") as unknown as [HTMLCanvasElement, HTMLCanvasElement];
  const gl = three.getContext("webgl2", { antialias: false }), g = flat.getContext("2d");
  const p = gl && program(gl);
  if (!gl || !g || !p) return; // This computer draws no 3D: the page stands without a picture.
  gl.useProgram(p);
  gl.enable(gl.BLEND);
  gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
  const uniform = (name: string) => gl.getUniformLocation(p, name);
  const at = { view: uniform("view"), t: uniform("t"), wave: uniform("wave"), dot: uniform("dot"), ink: uniform("ink"), accent: uniform("accent") };

  let still = reducedMotion();
  let w = 0, h = 0, zoom = 0, colour = { accent: "", card: "", text: "" };
  const prints: { buffer: WebGLBuffer; codes: string[] }[] = [];

  /** The place on the screen of a point of the print at rest: the same turn and view as in the shader. */
  const see = (x: number, y: number, t: number): [number, number, number] => {
    const a = 0.4 * Math.sin(t * 0.17), b = 0.17 * Math.sin(t * 0.12);
    const depth = -Math.sin(a) * x;
    const f = (zoom * h) / 2 / (FAR - (Math.cos(b) * depth - Math.sin(b) * y));
    return [w / 2 + Math.cos(a) * x * f, h / 2 - (Math.cos(b) * y + Math.sin(b) * depth) * f, f];
  };
  const mark = ([sx, sy]: [number, number], t: number, code: string, shown: number) => {
    const [x, y, f] = see(sx * SIZE, sy * SIZE, t), side = sx < 0 ? -1 : 1;
    const come = ease(shown * 2), half = ((SIDE / WIDE) * SIZE * f * (1.5 - 0.5 * come)) / 2, corner = half * 0.45;
    const end = x + side * (half + 30 * ease(shown * 2 - 0.4));
    g.globalAlpha = come;
    g.strokeStyle = colour.accent;
    g.lineWidth = 1.5;
    g.beginPath();
    for (const [i, j] of [[-1, -1], [1, -1], [1, 1], [-1, 1]] as const) {
      g.moveTo(x + i * half, y + j * (half - corner));
      g.lineTo(x + i * half, y + j * half);
      g.lineTo(x + i * (half - corner), y + j * half);
    }
    g.moveTo(x + side * half, y);
    g.lineTo(end, y);
    g.stroke();
    const words = code.slice(0, Math.round(ease(shown * 1.6 - 0.6) * 8)) + (shown === 1 ? `…${code.slice(-4)}` : "");
    if (!words) return;
    const wide = 122, left = Math.max(8, Math.min(w - wide - 8, side < 0 ? end - wide : end));
    g.fillStyle = colour.card;
    g.beginPath();
    g.roundRect(left, y - 14, wide, 28, 7);
    g.fill();
    g.fillStyle = colour.text;
    g.fillText(words, left + 9, y + 1);
  };

  const draw = (t: number) => {
    if (prints.length === 0) return;
    const all = prints.length === KINDS.length;
    const time = all ? t : 0; // the first print rests until the others are grown
    const n = Math.floor(time / TURN_S), s = time % TURN_S;
    const now = prints[n % KINDS.length]!, next = all ? prints[(n + 1) % KINDS.length]! : now;
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.uniform1f(at.t, time);
    gl.uniform1f(at.wave, waveAt(s));
    [now, next].forEach(({ buffer }, i) => {
      const place = gl.getAttribLocation(p, i ? "b" : "a");
      gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
      gl.enableVertexAttribArray(place);
      gl.vertexAttribPointer(place, 3, gl.FLOAT, false, 0, 0);
    });
    gl.drawArrays(gl.POINTS, 0, POINTS);
    g.clearRect(0, 0, w, h);
    if (w < 720) return; // no room beside the card
    SPOTS.forEach((spot, i) => {
      const { shown, next: later } = codeAt(s, spot[0], n === 0);
      if (shown > 0) mark(spot, time, (later ? next : now).codes[i]!, shown);
    });
  };

  let frame = 0, begun = 0, last = 0, slow = 0;
  const loop = (now: number) => {
    if (prints.length < KINDS.length) begun = now;
    slow = now - last > SLOW_MS ? slow + 1 : 0;
    last = now;
    if (slow > SLOW_MANY) still = true;
    draw(still ? 4 : Math.max(0, now - begun) / 1000);
    if (!still) frame = requestAnimationFrame(loop);
  };
  const look = () => {
    const d = Math.min(1.5, devicePixelRatio), css = getComputedStyle(document.documentElement);
    const read = (name: string) => css.getPropertyValue(name).trim();
    w = box.clientWidth;
    h = box.clientHeight;
    for (const c of [three, flat]) {
      c.width = Math.round(w * d);
      c.height = Math.round(h * d);
    }
    const fit = Math.min(1, Math.max(0.55, (w / 2 - 140) / (h * 0.64))); // room for the codes beside the print
    zoom = ZOOM * fit;
    gl.viewport(0, 0, three.width, three.height);
    gl.uniform2f(at.view, (zoom * h) / w, zoom);
    gl.uniform1f(at.dot, 1.8 * d * Math.max(0.7, (h / 860) * fit));
    gl.uniform3fv(at.ink, rgb(read("--text-3")));
    gl.uniform3fv(at.accent, rgb(read("--accent")));
    colour = { accent: read("--accent"), card: read("--card"), text: read("--text") };
    g.setTransform(d, 0, 0, d, 0, 0);
    g.font = "13px ui-monospace, Menlo, Consolas, monospace";
    g.textBaseline = "middle";
    if (still) draw(4);
  };
  look();

  const worker = new Worker(new URL("./print.worker.ts", import.meta.url), { type: "module" });
  worker.onmessage = ({ data }: MessageEvent<Print>) => {
    const buffer = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
    gl.bufferData(gl.ARRAY_BUFFER, data.points, gl.STATIC_DRAW);
    prints.push({ buffer, codes: data.codes });
    if (prints.length === 1) box.classList.add("ready");
    if (prints.length === KINDS.length) worker.terminate();
    if (still) draw(4);
  };
  // The computer took the graphics back: no codes over an empty place.
  three.addEventListener("webglcontextlost", () => {
    cancelAnimationFrame(frame);
    worker.terminate();
    box.classList.remove("ready");
  });
  const theme = new MutationObserver(look);
  theme.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
  addEventListener("resize", look);
  if (!still) frame = requestAnimationFrame(loop);
  return () => {
    cancelAnimationFrame(frame);
    worker.terminate();
    theme.disconnect();
    removeEventListener("resize", look);
    prints.forEach(({ buffer }) => gl.deleteBuffer(buffer));
    gl.deleteProgram(p);
  };
}

/** The form comes first: the picture starts when it stands. */
const AFTER_MS = 350;

export function PrintBackdrop() {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let stop: (() => void) | undefined;
    const timer = setTimeout(() => {
      try {
        stop = start(box.current!);
      } catch (e) {
        console.warn("the picture behind the sign-in could not be drawn", e); // the page works without it
      }
    }, AFTER_MS);
    return () => {
      clearTimeout(timer);
      stop?.();
    };
  }, []);
  return <div ref={box} className="backdrop" aria-hidden="true"><canvas /><canvas /></div>;
}
