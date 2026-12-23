// The entry of the Auditor server's pages: the same sign-in and frame as the main
// server's, with the Auditor's screens. It is built on its own, into dist-auditor.
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "../App";
import "../styles.css";
import { AUDITOR_SCREENS } from "./screens";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App screens={AUDITOR_SCREENS} accountsOnly />
  </StrictMode>,
);
