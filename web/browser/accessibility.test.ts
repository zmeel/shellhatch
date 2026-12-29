import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { after, test } from "node:test";
import type axe from "axe-core";
import type { Page } from "playwright-core";
import {
  launchChromium,
  logInToShellBox,
  origin,
  Profile,
  run,
  setUpPasskey,
  waitForText,
} from "./support.ts";

const axeSource = await readFile(createRequire(import.meta.url).resolve("axe-core/axe.min.js"), "utf8");
const rules = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const browser = await launchChromium();
after(() => browser.close());

async function findViolations(page: Page): Promise<string[]> {
  await page.evaluate(axeSource);
  return await page.evaluate(async (runOnly) => {
    const { violations } = await (globalThis as unknown as { axe: typeof axe }).axe.run({ runOnly });
    return violations.map(({ id, nodes }) => `${id}: ${nodes.map((node) => node.html).join(" ")}`);
  }, rules);
}

/** Checks one screen in light and dark, on a wide window and on a phone. */
async function checkScreen(page: Page, name: string): Promise<void> {
  for (const colorScheme of ["light", "dark"] as const) {
    for (const width of [1200, 360]) {
      await page.emulateMedia({ colorScheme });
      await page.setViewportSize({ width, height: 760 });
      await page.waitForTimeout(100);
      const where = `${name}, ${colorScheme}, ${String(width)} wide`;
      assert.deepEqual(await findViolations(page), [], where);
      const isTooWide = await page.evaluate(() => document.documentElement.scrollWidth > innerWidth);
      assert.equal(isTooWide, false, `${where}: has to scroll sideways`);
    }
  }
}

test("the login and setup pages are accessible", async () => {
  const profile = await Profile.open(browser);
  const page = await profile.newPage();
  await page.goto(`${origin}/login`);
  await checkScreen(page, "login");
  await page.goto(`${origin}/setup`);
  await checkScreen(page, "setup");
  await page.getByLabel("Setup code").fill("wrong");
  await page.keyboard.press("Enter");
  await page.locator("#message:not([hidden])").waitFor();
  await checkScreen(page, "setup-problem");
  await profile.context.close();
});

test("the terminal page is accessible", async () => {
  const profile = await Profile.open(browser);
  const page = await profile.newPage();
  await setUpPasskey(page);
  await waitForText(page, "Username:");
  await checkScreen(page, "shell-login");
  await logInToShellBox(page);
  await run(page, "ls --color=always /; echo done", /^done$/m);
  await checkScreen(page, "terminal");
  await page.getByRole("button", { name: "Menu" }).click();
  await checkScreen(page, "menu");
  await page.getByRole("button", { name: "Settings" }).click();
  await checkScreen(page, "settings");
  await page.getByRole("button", { name: "Done" }).click();
  await page.evaluate(() => { sessionStorage.clear(); });
  await page.reload();
  await page.getByText("Confirm with your passkey").waitFor();
  await checkScreen(page, "confirm");
  await profile.context.close();
});
