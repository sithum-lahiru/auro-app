import { defineConfig, type Plugin } from "vite";
import base from "./vite.config";

// Builds the console as plain files that need no server, with the made-up data
// of dev/demo-data.mjs inside, to host for someone to click through. Kept apart
// from vite.config.ts, so the demo data can't reach the product's build.
const demo: Plugin = {
  name: "auro-demo",
  // Before Vite reads the page, so it bundles the script.
  transformIndexHtml: {
    order: "pre",
    handler: () => [
      // First, so requests are answered before the console sends any.
      {
        tag: "script",
        attrs: { type: "module", src: "/dev/demo-browser.mjs" },
        injectTo: "head-prepend",
      },
      { tag: "meta", attrs: { name: "robots", content: "noindex" }, injectTo: "head" },
    ],
  },
  generateBundle() {
    // For Netlify: every address opens the console, and search engines stay out.
    this.emitFile({ type: "asset", fileName: "_redirects", source: "/* /index.html 200\n" });
    this.emitFile({
      type: "asset",
      fileName: "_headers",
      source: "/*\n  X-Robots-Tag: noindex, nofollow\n",
    });
  },
};

export default defineConfig({
  plugins: [demo, ...(base.plugins ?? [])],
  // The console offers Add on a library policy only here (policies/services/demo-add.ts).
  define: { "import.meta.env.VITE_DEMO": '"true"' },
  build: { outDir: "dist/demo", emptyOutDir: true },
  // No proxy: nothing here may reach a real API.
  preview: { host: "127.0.0.1", port: 4173, strictPort: true, proxy: {} },
});
