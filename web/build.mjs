// Bundles web/src into internal/server/web/app.js and copies the pinned
// vendor assets (fonts, icon sprite) next to it. Run via `make ui`; the
// output is committed so `go build ./...` needs no Node toolchain.
import { build } from "esbuild";
import { cpSync, mkdirSync, rmSync } from "node:fs";
import { fileURLToPath } from "node:url";
import path from "node:path";

const here = path.dirname(fileURLToPath(import.meta.url));
const outDir = path.join(here, "..", "internal", "server", "web");

await build({
  entryPoints: [path.join(here, "src", "main.jsx")],
  bundle: true,
  minify: true,
  sourcemap: false,
  jsx: "automatic",
  target: ["es2020"],
  outfile: path.join(outDir, "app.js"),
  logLevel: "info",
  // React/react-dom branch on this at require-time to pick their production
  // build (no dev-only warnings, smaller minified error codes) — must be
  // explicit since esbuild doesn't assume a NODE_ENV for browser bundles.
  define: { "process.env.NODE_ENV": '"production"' },
});

rmSync(path.join(outDir, "vendor"), { recursive: true, force: true });
mkdirSync(path.join(outDir, "vendor"), { recursive: true });
cpSync(path.join(here, "vendor"), path.join(outDir, "vendor"), { recursive: true });
