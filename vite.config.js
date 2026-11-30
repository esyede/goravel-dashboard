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
            // Content hashes in every file name: a new build gets new URLs, so
            // browsers never run a stale bundle and /build/assets can be
            // cached as immutable (see middleware.StaticCache).
            output: {
                entryFileNames: "assets/[name]-[hash].js",
                chunkFileNames: "assets/[name]-[hash].js",
                assetFileNames: "assets/[name]-[hash].[ext]",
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
