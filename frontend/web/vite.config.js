import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  // Default to root-absolute "/" so History routes and prerendered subpages
  // resolve /assets/* and /runtime-config.js consistently across nested paths.
  base: process.env.VITE_BASE_PATH || "/",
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
