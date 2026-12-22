/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  // Vitest empties CSS files unless asked; the motion tests read the stylesheet.
  test: { css: true },
});
