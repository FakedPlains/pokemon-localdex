import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  // Default to relative "./" so a single static build works on root domains
  // (VPS Docker, Cloudflare Pages) and subpaths (GitHub Pages /pokemon-localdex/).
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
