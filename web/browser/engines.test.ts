import assert from "node:assert/strict";
import { before, test } from "node:test";
import { firefox, webkit } from "playwright-core";
import type { Cookie } from "playwright-core";
import {
  launchChromium,
  logInToShellBox,
  origin,
  Profile,
  run,
  setUpPasskey,
} from "./support.ts";

// The developer container only has Chromium. CI runs all of them.
const engines = { firefox, webkit };
const wanted = (process.env["TEST_BROWSERS"] ?? "").split(" ").filter((name) => name !== "");

let cookies: Cookie[] = [];

// Only Chromium has virtual passkeys, so it signs in on behalf of the others.
async function signInWithChromium(): Promise<void> {
  const chromium = await launchChromium();
  const profile = await Profile.open(chromium);
  await setUpPasskey(await profile.newPage());
  cookies = await profile.context.cookies();
  await chromium.close();
}

if (wanted.length > 0) {
  before(signInWithChromium);
}

// V-16
async function useTerminal(name: string): Promise<void> {
  const engine = engines[name as keyof typeof engines];
  const browser = await engine.launch();
  const profile = await Profile.open(browser, { ignoreHTTPSErrors: true, permissions: [] });
  const page = await profile.context.newPage();
  await page.goto(`${origin}/login`);
  await page.getByRole("button", { name: "Sign in with passkey" }).waitFor();
  await profile.context.addCookies(cookies);
  await page.goto(origin);
  await page.getByRole("button", { name: "New terminal" }).last().click();
  await logInToShellBox(page);
  await run(page, String.raw`printf '\e[38;2;10;120;30mgreen\e[0m\n'`, /^green$/m);
  await page.getByRole("button", { name: "Menu" }).click();
  await page.getByRole("button", { name: "Settings" }).click();
  await page.getByRole("button", { name: "Dark" }).click();
  assert.deepEqual(profile.problems, []);
  await browser.close();
}

for (const name of wanted) {
  test(`${name} works without violating the Content Security Policy`, () => useTerminal(name));
}
