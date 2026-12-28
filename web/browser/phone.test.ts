import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import { devices } from "playwright-core";
import {
  launchChromium,
  logInToShellBox,
  Profile,
  run,
  screenText,
  setUpPasskey,
  waitForText,
} from "./support.ts";

const browser = await launchChromium();
const profile = await Profile.open(browser, devices["Pixel 7"]);
const page = await profile.newPage();

before(async () => {
  await setUpPasskey(page);
  await logInToShellBox(page);
});
after(() => browser.close());

test("the extra keys do what a phone keyboard cannot", async () => {
  await run(page, "echo started; sleep 60", /^started/m);
  await page.getByRole("button", { name: "Ctrl" }).tap();
  await page.keyboard.type("c");
  await waitForText(page, "^C");
  await page.getByRole("button", { name: "Arrow up" }).tap();
  await waitForText(page, /\^C[^]*\$ echo started; sleep 60/);
  await page.getByRole("button", { name: "Ctrl" }).tap();
  await page.keyboard.type("u");
  await run(page, "echo done", /^done$/m);
});

// V-18
test("the paste button waits for Enter as well", async () => {
  await page.evaluate(() => navigator.clipboard.writeText("echo pasted$((1+1))\n"));
  await page.getByRole("button", { name: "Paste" }).tap();
  await waitForText(page, "echo pasted$((1+1))");
  await page.waitForTimeout(200);
  assert.doesNotMatch(await screenText(page), /pasted2/);
  await page.keyboard.press("Enter");
  await waitForText(page, /^pasted2$/m);
});

test("a finger scrolls through old output", async () => {
  await run(page, "clear; seq 500; echo end", /^end$/m);
  const session = await profile.context.newCDPSession(page);
  await session.send("Input.synthesizeScrollGesture", { x: 150, y: 250, yDistance: 300 });
  await page.waitForTimeout(300);
  assert.doesNotMatch(await screenText(page), /^end$/m);
});

test("the text size can be changed in the settings", async () => {
  await page.getByRole("button", { name: "Menu" }).tap();
  await page.getByRole("button", { name: "Settings" }).tap();
  const columns = (): Promise<string | null> => page.locator(".terminal-text .xterm-rows").getAttribute("style");
  const before = await columns();
  await page.getByRole("dialog").getByRole("button", { name: "Larger" }).tap();
  await page.locator("dialog output", { hasText: "15" }).waitFor();
  assert.notEqual(await columns(), before);
});
