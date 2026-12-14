import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// The build goes straight into the Go package that embeds it.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: "../backend/internal/api/webdist",
    emptyOutDir: true,
  },
  server: {
    // `npm run dev` against a running rmconsole on its default port.
    proxy: {
      "/api": { target: "http://127.0.0.1:8080", ws: true },
    },
  },
});
