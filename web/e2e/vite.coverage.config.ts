// Build of the console for the end-to-end run: the normal build plus Istanbul statement
// counters (window.__coverage__) for every file under web/src. Not used for releases.
import { fileURLToPath } from "node:url";
import { defineConfig, mergeConfig } from "vite";
import istanbul from "vite-plugin-istanbul";
import base from "../vite.config";

const web = fileURLToPath(new URL("..", import.meta.url));

export default mergeConfig(base, defineConfig({
  root: web,
  plugins: [istanbul({ cwd: web, include: "src/**/*", extension: [".ts", ".tsx"], forceBuildInstrument: true, requireEnv: false })],
  build: { outDir: fileURLToPath(new URL("../../control/internal/webui/dist", import.meta.url)), emptyOutDir: true, sourcemap: false },
}));
