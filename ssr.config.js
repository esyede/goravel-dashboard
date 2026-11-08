import { defineConfig } from "vite";
import path from "node:path";
import { svelte, vitePreprocess } from "@sveltejs/vite-plugin-svelte";
import laravel from "laravel-vite-plugin";

export default defineConfig({
  plugins: [
    laravel({
      input: ["resources/js/app.js", "resources/css/app.css"],
      ssr: "resources/js/ssr.js", // Enable SSR
      publicDirectory: "public",
      buildDirectory: "resources/bootstrap",
      refresh: true,
    }),
    svelte({ preprocess: vitePreprocess() }),
  ],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "resources/js"),
    },
  },
  build: {
    ssr: true, // Enable SSR
    outDir: "resources/bootstrap",
    rolldownOptions: {
      input: "resources/js/ssr.js",
      output: {
        entryFileNames: "assets/[name].js",
        chunkFileNames: "assets/[name].js",
        assetFileNames: "assets/[name][extname]",
      },
    },
  },
});
