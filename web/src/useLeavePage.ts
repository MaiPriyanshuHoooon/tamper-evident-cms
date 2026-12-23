import { useEffect, useRef } from "react";
import { lockToken } from "./sign";

/**
 * For the screens without a sign-in: the officer may close or reload the page in the middle of a step, so the
 * token is locked then too. `left` clears what the page holds, because a browser can keep it for the Back button.
 */
export function useLeavePage(left: () => void) {
  const latest = useRef(left);
  latest.current = left;
  useEffect(() => {
    const leave = () => {
      latest.current();
      // The page is going away, so a warning could not be read; removing the token ends the sitting too.
      void lockToken();
    };
    window.addEventListener("pagehide", leave);
    return () => window.removeEventListener("pagehide", leave);
  }, []);
}
