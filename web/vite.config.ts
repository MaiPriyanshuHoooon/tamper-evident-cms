/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Development only: `npm run dev` passes /api on to a running cms-server with
// test data. The server accepts its own origin only, so the header is rewritten.
// If its certificate is from a test authority, set NODE_EXTRA_CA_CERTS to it.
const target = "https://127.0.0.1:8443";

export default defineConfig({
  plugins: [react()],
  server: { proxy: { "/api": { target, changeOrigin: true, headers: { origin: target } } } },
  // Vitest empties CSS files unless asked; the motion tests read the stylesheet.
  test: { css: true },
});
