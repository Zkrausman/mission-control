import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// This preview is not served by the managed Go dashboard. No proxy,
// public listener, or legacy root service-worker changes are made by this slice.
export default defineConfig({
  base: "./",
  plugins: [react()],
  server: {host: "127.0.0.1", strictPort: true},
  preview: {host: "127.0.0.1", strictPort: true},
  build: {sourcemap: false, target: "es2022", outDir: "dist"}
});
