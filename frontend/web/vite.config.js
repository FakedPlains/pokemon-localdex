import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  // Default to relative "./" so static assets resolve consistently across
  // Cloudflare Pages deployments and local static previews.
  base: process.env.VITE_BASE_PATH || "./",
  publicDir: "public",
  build: {
    outDir: "../dist",
    emptyOutDir: true,
  },
  server: {
    host: true,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:3030",
        rewrite: (path) => path.replace(/^\/api/, ""),
      },
    },
  },
});
