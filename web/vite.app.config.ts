import { writeFileSync } from "node:fs";
import { resolve } from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// Builds the interface of the Windows app into the directory that the program embeds.
const out = resolve(import.meta.dirname, "../cmd/app/dist");

export default defineConfig({
  root: resolve(import.meta.dirname, "src/desktop"),
  publicDir: false,
  base: "./",
  plugins: [
    react(),
    tailwindcss(),
    { name: "keep-placeholder", closeBundle: () => writeFileSync(resolve(out, "placeholder.txt"), 'The interface is built into this directory by "npm run build:app" in web/.\n') },
  ],
  build: { outDir: out, emptyOutDir: true, target: "es2022", chunkSizeWarningLimit: 1200 },
});
