import { defineConfig } from "vite";
import path from "node:path";
import laravel from "laravel-vite-plugin";
import { svelte, vitePreprocess } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
export default defineConfig({
    plugins: [
        laravel({
            input: ["resources/js/app.js", "resources/css/app.css"],
            publicDirectory: "public",
            buildDirectory: "build",
            refresh: true,
        }),
        svelte({
            preprocess: vitePreprocess(),
        }),
        tailwindcss(),
    ],
    resolve: {
        alias: {
            "@": path.resolve(import.meta.dirname, "resources/js"),
        },
    },
    build: {
        manifest: true, // Generate manifest.json file
        outDir: "public/build",
        emptyOutDir: true,
        rolldownOptions: {
            input: ["resources/js/app.js", "resources/css/app.css"],
            output: {
                entryFileNames: "assets/[name].js",
                chunkFileNames: "assets/[name].js",
                assetFileNames: "assets/[name].[ext]",
            },
        },
    },
    server: {
        hmr: {
            host: "localhost",
        },
        host: "localhost",
        port: 3200,
    },
});
