import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Production output may be explicitly staged into the isolated Go preview
// route. No public listener or legacy root service-worker change.
export default defineConfig({
  base: "./",
  plugins: [react()],
  server: {host: "127.0.0.1", strictPort: true},
  preview: {host: "127.0.0.1", strictPort: true},
  // The preview ships one entry bundle with no modulepreload links.
  build: {sourcemap: false, target: "es2022", outDir: "dist", modulePreload: {polyfill: false}}
});
