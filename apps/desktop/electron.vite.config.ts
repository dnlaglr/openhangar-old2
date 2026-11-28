import { resolve } from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "electron-vite";

export default defineConfig({
  main: {
    build: { externalizeDeps: { exclude: ["@openhangar/protocol"] } },
  },
  preload: {
    build: { rollupOptions: { output: { format: "cjs" } } },
  },
  renderer: {
    resolve: { alias: { "@brand": resolve("../../assets/brand") } },
    plugins: [react(), tailwindcss()],
  },
});
