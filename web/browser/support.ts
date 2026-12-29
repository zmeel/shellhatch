import assert from "node:assert/strict";
import { randomInt } from "node:crypto";
import { chromium, request } from "playwright-core";
import type { APIResponse, Browser, BrowserContext, Page } from "playwright-core";

export function setting(name: string): string {
  const value = process.env[name];
  assert.ok(value, `${name} is missing. Start these tests with 'make check-browser'.`);
  return value;
}

export const origin = setting("TEST_ORIGIN");
export const username = setting("TEST_USERNAME");
export const password = setting("TEST_PASSWORD");

/** Chromium only offers passkeys on trusted sites, so it trusts just our test key. */
export async function launchChromium(): Promise<Browser> {
  return await chromium.launch({
    args: [`--ignore-certificate-errors-spki-list=${setting("TEST_KEY_HASH")}`],
  });
}

/** One browser profile, which remembers every violation of the CSP and every crash. */
export class Profile {
  readonly context: BrowserContext;
  readonly problems: string[] = [];

  constructor(context: BrowserContext) {
    this.context = context;
    context.setDefaultTimeout(8000);
    context.on("page", (page) => {
      page.on("pageerror", (error) => this.problems.push(error.message));
      page.on("console", (message) => {
        if (/content.security.policy/i.test(message.text())) {
          this.problems.push(message.text());
        }
      });
    });
  }

  static async open(browser: Browser, options = {}): Promise<Profile> {
    const client = `198.51.100.${String(randomInt(1, 250))}`;
    const context = await browser.newContext({
      extraHTTPHeaders: { "Test-Client": client },
      permissions: ["clipboard-read", "clipboard-write"],
      ...options,
    });
    return new Profile(context);
  }

  /** Opens a page with its own virtual passkey device. */
  async newPage(isUserVerified = true): Promise<Page> {
    const page = await this.context.newPage();
    const session = await this.context.newCDPSession(page);
    await session.send("WebAuthn.enable");
    await session.send("WebAuthn.addVirtualAuthenticator", {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified,
        automaticPresenceSimulation: true,
      },
    });
    return page;
  }
}

/** Speaks to the test itself. Only here, the unknown certificate does not matter. */
async function control(path: string, form: Record<string, string>): Promise<APIResponse> {
  const client = await request.newContext({ ignoreHTTPSErrors: true });
  return await client.post(`${origin}/test/${path}`, { form });
}

async function requestSetupCode(): Promise<string> {
  const response = await control("setup-code", {});
  assert.equal(response.status(), 200, await response.text());
  return await response.text();
}

/** Steers the stand-in for Cloudflare: how long its tokens last, or none at all. */
export async function setAccess(lifetime: string, offline = false): Promise<void> {
  const response = await control("access", { lifetime, offline: offline ? "yes" : "no" });
  assert.equal(response.status(), 200);
}

/** Replaces the passkey, which also signs out everybody else. */
export async function setUpPasskey(page: Page): Promise<void> {
  await page.goto(`${origin}/setup`);
  await page.getByLabel("Setup code").fill(await requestSetupCode());
  await page.getByRole("button", { name: "Create passkey" }).click();
  await page.getByRole("button", { name: "Sign in with new passkey" }).click();
  await page.waitForURL(`${origin}/`);
}

export async function signIn(page: Page): Promise<void> {
  await page.goto(`${origin}/login`);
  await page.getByRole("button", { name: "Sign in with passkey" }).click();
  await page.waitForURL(`${origin}/`);
}

type ClickOptions = Parameters<Page["mouse"]["click"]>[2];

/** Clicks where a person would. In xterm.js, another layer lies over the text. */
export async function clickText(page: Page, text: string, options: ClickOptions = {}): Promise<void> {
  const line = page.locator(".terminal-text:not([hidden]) .xterm-rows span", { hasText: text });
  const box = await line.last().boundingBox();
  assert.ok(box, `"${text}" is not on the screen`);
  // xterm.js looks for links again when the mouse comes from another line.
  await page.mouse.move(box.x + 8, box.y + 10 * box.height);
  await page.mouse.move(box.x + 8, box.y + box.height / 2);
  await page.mouse.click(box.x + 12, box.y + box.height / 2, options);
}

/** Everything xterm.js shows, as one text. */
export async function screenText(page: Page): Promise<string> {
  const rows = page.locator(".terminal-text:not([hidden]) .xterm-rows > div");
  return (await rows.allInnerTexts()).join("\n").replaceAll("\u00a0", " ");
}

export async function waitForText(page: Page, expected: string | RegExp): Promise<string> {
  const deadline = Date.now() + 10_000;
  for (;;) {
    const text = await screenText(page);
    if (typeof expected === "string" ? text.includes(expected) : expected.test(text)) {
      return text;
    }
    assert.ok(Date.now() < deadline, `"${String(expected)}" did not appear in:\n${text}`);
    await page.waitForTimeout(30);
  }
}

export async function logInToShellBox(page: Page): Promise<void> {
  await waitForText(page, "Username:");
  await page.keyboard.type(`${username}\n`);
  await waitForText(page, "Password:");
  await page.keyboard.type(`${password}\n`);
  await waitForText(page, "$");
  await page.getByText("Connected to shell box").waitFor();
}

/** Types a command and waits for its output, not for its echo. */
export async function run(page: Page, command: string, expected: string | RegExp): Promise<string> {
  await page.keyboard.type(`${command}\n`);
  return await waitForText(page, expected);
}
