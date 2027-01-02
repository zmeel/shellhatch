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

/** Like Safari, which first asks with a small button of its own. */
function askBeforePasting(): void {
  (document.activeElement as HTMLElement).blur();
  const clipboard = navigator.clipboard;
  clipboard.readText = async () => {
    await new Promise((resolve) => { addEventListener("allow-paste", resolve, { once: true }); });
    Reflect.deleteProperty(clipboard, "readText");
    return "echo allowed";
  };
}

// Safari refuses the paste when the focus moves before the user has answered.
test("the paste button leaves the focus alone until the browser has answered", async () => {
  const focused = (): Promise<string | undefined> => page.evaluate(() => document.activeElement?.tagName);
  await page.evaluate(askBeforePasting);
  await page.getByRole("button", { name: "Paste" }).tap();
  await page.waitForTimeout(200);
  assert.equal(await focused(), "BODY");
  await page.evaluate(() => dispatchEvent(new Event("allow-paste")));
  await waitForText(page, "echo allowed");
  assert.equal(await focused(), "TEXTAREA");
  await page.keyboard.press("Enter");
  await waitForText(page, /^allowed$/m);
});

// V-18
test("clipboard text inserted by the phone keyboard waits for Enter too", async () => {
  await run(page, "clear", /^[^\n]*\$ *\n*$/);
  const session = await profile.context.newCDPSession(page);
  await session.send("Input.insertText", { text: "echo first$((1+1))\necho second$((2+2))\n" });
  await waitForText(page, "echo second$((2+2))");
  await page.waitForTimeout(200);
  assert.doesNotMatch(await screenText(page), /first2/);
  await page.keyboard.press("Enter");
  await waitForText(page, /^first2\nsecond4$/m);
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
  await page.getByRole("dialog").getByRole("button", { name: "Larger" }).tap();
  await page.locator("dialog output", { hasText: "15" }).waitFor();
  const size = await page.locator(".xterm-rows").evaluate((rows) => getComputedStyle(rows).fontSize);
  assert.equal(size, "15px");
});

test("a tablet has the extra keys as well, a computer does not", async () => {
  const tablet = await Profile.open(browser, devices["iPad Pro 11 landscape"]);
  const tabletPage = await tablet.newPage();
  await setUpPasskey(tabletPage);
  await logInToShellBox(tabletPage);
  await tabletPage.evaluate(() => navigator.clipboard.writeText("echo from-tablet"));
  await tabletPage.getByRole("button", { name: "Paste" }).tap();
  await waitForText(tabletPage, "echo from-tablet");
  const computerPage = await (await Profile.open(browser)).newPage();
  await setUpPasskey(computerPage);
  await logInToShellBox(computerPage);
  assert.equal(await computerPage.getByRole("button", { name: "Paste" }).isVisible(), false);
});
