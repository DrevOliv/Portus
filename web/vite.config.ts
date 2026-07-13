import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// Build output goes to web/dist, which the Go binary embeds (see web/embed.go).
// In dev, `npm run dev` serves on :5173 and proxies /api to the mock API on
// :8080 (run `npm run mock` / `make mock` in another terminal), so the SPA talks
// to a fake backend without CORS or a Pi.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    proxy: {
      "/api": "http://localhost:8080",
    },
  },
});
