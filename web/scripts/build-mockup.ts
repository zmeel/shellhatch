import { mkdir, readFile, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

const mockup = new URL("../mockup/", import.meta.url);
const output = new URL("../dist/", import.meta.url);

async function bundle(entry: string): Promise<string> {
  const result = await build({
    entryPoints: [fileURLToPath(new URL(entry, mockup))],
    bundle: true,
    format: "iife",
    target: "es2023",
    write: false,
  });
  const file = result.outputFiles[0];
  if (file === undefined) {
    throw new Error(`esbuild produced nothing for ${entry}`);
  }
  return file.text;
}

function replaceOnce(html: string, tag: string, replacement: string): string {
  if (html.split(tag).length !== 2) {
    throw new Error(`Expected exactly one ${tag} in the mockup`);
  }
  return html.replace(tag, () => replacement);
}

/** One file without external parts, so it opens from disk on any device. */
async function buildMockup(): Promise<void> {
  const [page, styles, script] = await Promise.all([
    readFile(new URL("index.html", mockup), "utf8"),
    bundle("mockup.css"),
    bundle("mockup.ts"),
  ]);
  const styleTag = '<link rel="stylesheet" href="mockup.css" />';
  const scriptTag = '<script type="module" src="mockup.js"></script>';
  const withStyles = replaceOnce(page, styleTag, `<style>\n${styles}</style>`);
  const complete = replaceOnce(withStyles, scriptTag, `<script>\n${script}</script>`);
  await mkdir(output, { recursive: true });
  await writeFile(new URL("mockup.html", output), complete);
}

await buildMockup();
