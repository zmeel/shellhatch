import assert from "node:assert/strict";
import { after, before, test } from "node:test";
import type { Page } from "playwright-core";
import {
  clickText,
  launchChromium,
  logInToShellBox,
  origin,
  Profile,
  run,
  screenText,
  setAccess,
  setUpPasskey,
  signIn,
  username,
  waitForText,
} from "./support.ts";

const browser = await launchChromium();
const profile = await Profile.open(browser);
const page = await profile.newPage();
const prompt = `${username}@shellbox`;

before(async () => {
  await setUpPasskey(page);
  await logInToShellBox(page);
});
after(async () => {
  await browser.close();
});

async function copy(from: Page, text: string): Promise<void> {
  await from.evaluate((copied) => navigator.clipboard.writeText(copied), text);
}

async function clearScreen(): Promise<void> {
  await page.keyboard.press("Control+c");
  await run(page, "clear", new RegExp(`^${prompt}[^\\n]*\\$ *\\n*$`));
}

// V-18
test("Ctrl+C stops a program, or copies a selection", async () => {
  await clearScreen();
  await run(page, "echo copied; sleep 60", /^copied/m);
  await clickText(page, "copied", { clickCount: 2 });
  await page.keyboard.press("Control+c");
  await page.waitForFunction(async () => (await navigator.clipboard.readText()) === "copied");
  assert.doesNotMatch(await screenText(page), /\^C/);
  await page.keyboard.press("Control+c");
  await waitForText(page, "^C");
});

// V-18
test("a paste of several lines waits for Enter", async () => {
  await clearScreen();
  await copy(page, "echo one$((1+1))\r\necho three$((2+2))\n");
  await page.keyboard.press("Control+v");
  const pasted = await waitForText(page, "echo three$((2+2))");
  assert.doesNotMatch(pasted, /one2|three4/);
  await page.keyboard.press("Enter");
  await waitForText(page, /^one2\nthree4$/m);
});

// V-18
test("a poisoned clipboard cannot run a command", async () => {
  await clearScreen();
  await copy(page, "echo harmless\u001b[201~\necho hac$((1))ked\n");
  await page.keyboard.press("Control+v");
  await waitForText(page, "echo hac$((1))ked");
  await page.waitForTimeout(300);
  assert.doesNotMatch(await screenText(page), /hac1ked/);
});

async function waitForClipboard(expected: string): Promise<void> {
  await page.waitForFunction(async (text) => (await navigator.clipboard.readText()) === text, expected);
}

async function rightClick(modifiers: ("Control" | "Shift")[] = []): Promise<void> {
  await page.locator(".terminal-text:not([hidden])").click({ button: "right", modifiers });
}

// V-18
test("selecting copies and a right-click pastes, without running anything", async () => {
  await clearScreen();
  await run(page, "echo echo-this", /^echo-this/m);
  await clickText(page, "echo-this", { clickCount: 3 });
  await waitForClipboard("echo-this");
  await rightClick();
  await waitForText(page, /\$ echo-this *$/m);
  await clearScreen();
  await copy(page, "echo one$((1+1))\u001b[201~\necho three$((2+2))\n");
  await rightClick();
  await waitForText(page, "echo three$((2+2))");
  await page.waitForTimeout(300);
  assert.doesNotMatch(await screenText(page), /one2|three4/);
});

// V-18
test("selecting in the same place again copies again", async () => {
  for (const word of ["first", "other"]) {
    await clearScreen();
    await run(page, `echo ${word}`, new RegExp(`^${word}`, "m"));
    await clickText(page, word, { clickCount: 2 });
    await waitForClipboard(word);
  }
});

test("a click without a selection leaves the clipboard alone", async () => {
  await clearScreen();
  await copy(page, "untouched");
  await run(page, "echo nothing", /^nothing/m);
  await clickText(page, "nothing");
  await rightClick(["Control"]);
  await page.waitForTimeout(300);
  assert.equal(await page.evaluate(() => navigator.clipboard.readText()), "untouched");
  assert.doesNotMatch(await screenText(page), /untouched/);
});

test("a program that uses the mouse gets the right-click itself", async () => {
  await clearScreen();
  await copy(page, "from-clipboard");
  await run(page, String.raw`printf '\e[?1000h\e[?1006hready\n'; cat -v`, /^ready/m);
  await rightClick();
  await waitForText(page, /\^\[\[<2;/);
  assert.doesNotMatch(await screenText(page), /from-clipboard/);
  await rightClick(["Shift"]);
  await waitForText(page, "from-clipboard");
  await page.keyboard.press("Control+c");
  await run(page, String.raw`printf '\e[?1000l\e[?1006l'; echo off`, /^off/m);
});

// V-17
test("programs cannot use the clipboard, and their titles are cleaned", async () => {
  await clearScreen();
  await copy(page, "untouched");
  const hostile = String.raw`printf '\e]52;c;aGFja2Vk\a\e]0;<b>x</b>\u202e%0100d\a'; sleep 60`;
  await page.keyboard.type(`${hostile}\n`);
  await page.locator(".tab-active .tab-name").getByText(`<b>x</b>${"0".repeat(51)}…`).waitFor();
  assert.equal(await page.evaluate(() => navigator.clipboard.readText()), "untouched");
  await page.keyboard.press("Control+c");
});

// V-17
test("a link shows its real address first, and only web links open", async () => {
  await clearScreen();
  const link = (address: string, text: string): string =>
    String.raw`printf '\e]8;;${address}\e\\${text}\e]8;;\e\\\n'`;
  await run(page, link("https://evil.example/x", "https://bank.example"), /^https:\/\/bank/m);
  await clickText(page, "https://bank.example", { button: "right" });
  await waitForText(page, "$ untouched");
  assert.equal(await page.locator("#link-dialog").isVisible(), false);
  await page.keyboard.press("Control+c");
  await clickText(page, "https://bank.example");
  await page.locator("#link-address", { hasText: "https://evil.example/x" }).waitFor();
  await page.getByRole("button", { name: "Cancel" }).click();
  await run(page, link("javascript:alert(1)", "script-link"), /^script-link/m);
  await clickText(page, "script-link");
  await run(page, link("https://bank.example@evil.example/", "fake-bank"), /^fake-bank/m);
  await clickText(page, "fake-bank");
  await page.getByText("This link was not opened").waitFor();
  assert.equal(await page.locator("#link-dialog").isVisible(), false);
});

// V-17, V-24
test("a refresh brings the terminal back without questions or replayed answers", async () => {
  await clearScreen();
  // Asks xterm.js three questions, and throws the answers away.
  const questions = String.raw`marker=still-here; stty -echo; printf 'asked\e[c\e[6n\e]10;?\a'`;
  await run(page, `${questions}; cat > /dev/null`, /^asked/m);
  await page.waitForTimeout(300);
  await page.keyboard.press("Control+c");
  await page.keyboard.type("stty echo\n");
  await clearScreen();
  await run(page, "echo ready", /^ready$/m);
  await page.reload();
  await waitForText(page, /^ready$/m);
  await page.getByText("Connected to shell box").waitFor();
  await run(page, "echo $marker", /^still-here$/m);
  assert.doesNotMatch(await screenText(page), /rgb:|;\d+R|\?\d;\d/);
});

// V-24
test("a lost connection comes back by itself", async () => {
  await clearScreen();
  await setAccess("1h", true);
  await page.getByText("Reconnecting").waitFor();
  await setAccess("1h");
  await page.getByText("Connected to shell box").waitFor();
  await run(page, "echo back", /^back$/m);
});

// V-24
test("another tab needs the passkey, and then takes over", async () => {
  const other = await profile.context.newPage();
  await other.goto(origin);
  await other.getByText("Confirm with your passkey").waitFor();
  assert.doesNotMatch(await screenText(other), new RegExp(prompt));
  await other.getByRole("button", { name: "New terminal" }).last().click();
  await waitForText(other, "Username:");
  await other.close();
});

// V-08, V-24
test("signing in again continues the terminal without the reconnect key", async () => {
  await run(page, "marker=moved; clear; echo here", /^here$/m);
  await page.evaluate(() => { sessionStorage.clear(); });
  await profile.context.clearCookies();
  await signIn(page);
  await waitForText(page, /^here$/m);
  await run(page, "echo $marker", /^moved$/m);
});

// V-06
test("the page warns before signing out, and one click prevents it", async () => {
  const almostOver = { remainingSeconds: 100, extendable: true, idleMinutes: 30 };
  await page.route("**/api/heartbeat", (route) => route.fulfill({ json: almostOver }));
  await page.reload();
  await page.getByText("You will be signed out in 2 minutes.").waitFor();
  await page.unroute("**/api/heartbeat");
  await page.getByRole("button", { name: "Stay signed in" }).click();
  await page.getByText("Connected to shell box").waitFor();
});

// V-06: without a connection, the page has to watch the clock itself.
test("an expired session disappears from the screen, also when offline", async () => {
  const other = await profile.newPage();
  const lastSecond = { remainingSeconds: 1, extendable: false, idleMinutes: 30 };
  await other.route("**/api/heartbeat", (route) => route.fulfill({ json: lastSecond }), { times: 1 });
  await other.goto(origin);
  await other.locator(".xterm").first().waitFor();
  await other.route("**/api/heartbeat", (route) => route.abort());
  await other.waitForURL(`${origin}/login`);
  await other.close();
});

async function edges(selector: string): Promise<{ bottom: number; right: number }> {
  const box = await page.locator(`.terminal-text:not([hidden])${selector}`).boundingBox();
  assert.ok(box);
  return { bottom: box.y + box.height, right: box.x + box.width };
}

test("the last line and column are visible at every window size", async () => {
  for (let size = 600; size < 624; size += 3) {
    await page.setViewportSize({ width: 300 + size, height: size });
    await page.waitForTimeout(100);
    const [area, text] = [await edges(""), await edges(" .xterm-screen")];
    assert.ok(area.bottom - text.bottom >= 10, `the last line is cut off at a height of ${String(size)}`);
    assert.ok(area.right - text.right >= 6, `the last column is cut off at a height of ${String(size)}`);
  }
  await page.setViewportSize({ width: 1280, height: 720 });
});

test("the space around the text has the colour of the terminal", async () => {
  const colours = await page.evaluate(() =>
    [".terminal-text:not([hidden]) .xterm-viewport", ".xterm-scrollable-element"].map((selector) => {
      const element = document.querySelector(selector);
      return element ? getComputedStyle(element).backgroundColor : "missing";
    }));
  assert.equal(colours[0], colours[1]);
});

test("tabs open, switch and close", async () => {
  const before = await page.locator(".tab").count();
  await page.getByRole("button", { name: "New terminal", exact: true }).first().click();
  await waitForText(page, "Username:");
  assert.equal(await page.locator(".tab").count(), before + 1);
  await page.locator(".tab-active .tab-close").click();
  await page.waitForFunction((count) => document.querySelectorAll(".tab").length === count, before);
  await page.locator(".tab-name").first().click();
  await waitForText(page, prompt);
});

test("the keyboard can leave the terminal", async () => {
  await page.locator(".terminal-text:not([hidden]) textarea").focus();
  await page.keyboard.press("Control+Shift+Space");
  assert.equal(await page.evaluate(() => document.activeElement?.className), "tab-name");
});

// V-07, V-17: nothing stays on screen once Cloudflare wants a new sign-in.
test("an expired Access sign-in locks the page", async () => {
  await setAccess("0s");
  await page.getByText("Sign in at Cloudflare again").waitFor();
  assert.equal(await page.locator(".xterm").count(), 0);
  await setAccess("1h");
  await page.getByRole("button", { name: "Sign in again" }).click();
  await waitForText(page, prompt);
});

// V-09
test("logging out closes everything and shows the login page", async () => {
  await page.getByRole("button", { name: "Menu" }).click();
  await page.getByRole("button", { name: "Log out" }).click();
  await page.waitForURL(`${origin}/login`);
  await signIn(page);
  await waitForText(page, "Username:");
  assert.equal(await page.locator(".tab").count(), 1);
});

// V-16
test("nothing violated the Content Security Policy", () => {
  assert.deepEqual(profile.problems, []);
});
