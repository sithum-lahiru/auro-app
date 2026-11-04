import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// The route tree is generated into src/generated/, where the repo's guards
// already treat files as generated (ADR-017).
export default defineConfig({
  plugins: [
    tanstackRouter({
      target: "react",
      autoCodeSplitting: true,
      routesDirectory: "src/routes",
      generatedRouteTree: "src/generated/routeTree.gen.ts",
    }),
    react(),
    tailwindcss(),
  ],
  build: {
    // The registry binary embeds this folder (ADR-015).
    outDir: "../internal/console/dist",
    emptyOutDir: true,
  },
  server: {
    // Cookies are scoped to the host, and the realm's redirect URIs name
    // 127.0.0.1, so the dev server never answers as localhost.
    host: "127.0.0.1",
    port: 5173,
    strictPort: true,
    // The Go server owns sign-in and the session cookie, so the dev server
    // proxies /api and /auth/ to it (ADR-015). The string form would rewrite
    // the Host header to 127.0.0.1:8080. The object form keeps the browser's,
    // so when Go's cross-origin check falls back to comparing Origin with
    // Host, both say 127.0.0.1:5173.
    proxy: {
      "/api": { target: "http://127.0.0.1:8080", changeOrigin: false },
      "/auth/": { target: "http://127.0.0.1:8080", changeOrigin: false },
    },
  },
});
