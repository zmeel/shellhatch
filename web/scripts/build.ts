import { copyFile, mkdir, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

// The Go program embeds this folder.
const output = new URL("../../internal/assets/dist/", import.meta.url);
const pages = new URL("../pages/", import.meta.url);
const parts = new URL("parts/", pages);
const source = new URL("../src/", import.meta.url);

/** The name says whether a file is served before (public) or after (app) signing in. */
const bundles = {
  "public/early": new URL("shared/early.ts", source),
  "public/login": new URL("login/login.ts", source),
  "public/setup": new URL("login/setup.ts", source),
  "public/login-styles": new URL("login.css", pages),
  "app/terminal": new URL("terminal/main.ts", source),
  "app/terminal-styles": new URL("terminal.css", pages),
};

async function emptyOutput(): Promise<void> {
  await mkdir(output, { recursive: true });
  for (const name of await readdir(output)) {
    if (name !== ".gitkeep") {
      await rm(new URL(name, output), { recursive: true });
    }
  }
}

async function bundle(): Promise<void> {
  const entryPoints = Object.entries(bundles).map(([out, file]) => ({
    out: out.replace("-styles", ""),
    in: fileURLToPath(file),
  }));
  await build({
    entryPoints,
    outdir: fileURLToPath(output),
    bundle: true,
    format: "esm",
    minify: true,
    target: "es2023",
    legalComments: "inline",
  });
}

async function includeParts(html: string): Promise<string> {
  const pieces = html.split(/<!-- include: ([a-z-]+\.html) -->/);
  const filled = pieces.map(async (piece, index) =>
    index % 2 === 0 ? piece : await readFile(new URL(piece, parts), "utf8"),
  );
  return (await Promise.all(filled)).join("");
}

async function writePages(): Promise<void> {
  const names = (await readdir(pages)).filter((name) => name.endsWith(".html"));
  for (const name of names) {
    const html = await readFile(new URL(name, pages), "utf8");
    await writeFile(new URL(name, output), await includeParts(html));
  }
}

async function copyImages(): Promise<void> {
  for (const name of ["lens.svg", "icon.svg", "touch-icon.png"]) {
    await copyFile(new URL(name, pages), new URL(`public/${name}`, output));
  }
}

await emptyOutput();
await bundle();
await writePages();
await copyImages();
