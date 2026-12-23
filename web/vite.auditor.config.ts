import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The Auditor server's pages, the setting `web` of cms-auditor (FR-AUD-09).
export default defineConfig({
  root: "auditor",
  plugins: [react()],
  build: { outDir: "../dist-auditor", emptyOutDir: true },
});
