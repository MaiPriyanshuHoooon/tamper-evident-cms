// One signing at a time (finding C3 of M5). While it runs, the page cannot be changed or left, so what is on the
// screen stays what is being signed and the answer is seen. Cancel in the signing program ends it.
import { m } from "./i18n";
import { useSyncExternalStore } from "react";
import type { Outcome } from "./motion";

let signing = false;
const listeners = new Set<() => void>();
const set = (to: boolean) => {
  signing = to;
  listeners.forEach((changed) => changed());
};
const subscribe = (changed: () => void) => {
  listeners.add(changed);
  return () => void listeners.delete(changed);
};

export const isSigning = () => signing;
export const useSigning = () => useSyncExternalStore(subscribe, isSigning, isSigning);

const HERE: Outcome = { ok: false, message: m("Nothing was saved. Something else is being signed. Answer it in the signing program first.") };
const ELSEWHERE: Outcome = { ok: false, message: m("Nothing was saved. Something is being signed in another tab of this browser. Finish it there first.") };

export async function whileSigning(act: () => Promise<Outcome>): Promise<Outcome> {
  if (signing) return HERE;
  set(true);
  try {
    // limit: a browser without the lock API does not keep a second tab out; the signing program still takes one request at a time.
    const locks = globalThis.navigator?.locks;
    if (!locks) return await act();
    return await locks.request("cms-signing", { ifAvailable: true }, (lock) => (lock ? act() : Promise.resolve(ELSEWHERE)));
  } finally {
    set(false);
  }
}
