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
    // The Go server owns login and the session cookie, so the dev server
    // proxies /api to it (ADR-015).
    proxy: {
      "/api": "http://127.0.0.1:8080",
    },
  },
});
