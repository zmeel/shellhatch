import assert from "node:assert/strict";
import { after, test } from "node:test";
import { launchChromium, origin, Profile, setUpPasskey, signIn } from "./support.ts";

const browser = await launchChromium();
after(() => browser.close());

// V-05, V-10
test("a passkey is set up with a code, and then signs in", async () => {
  const profile = await Profile.open(browser);
  const page = await profile.newPage();
  await setUpPasskey(page);
  await profile.context.clearCookies();
  await signIn(page);
  assert.deepEqual(profile.problems, []);
  await profile.context.close();
});

// V-05
test("without the passkey the page says what to do", async () => {
  const profile = await Profile.open(browser);
  const page = await profile.newPage();
  // The virtual passkey device cannot cancel a request, as a person would.
  await page.addInitScript(() => {
    navigator.credentials.get = () => Promise.reject(new DOMException("", "NotAllowedError"));
  });
  await page.goto(origin);
  assert.equal(page.url(), `${origin}/login`);
  await page.getByRole("button", { name: "Sign in with passkey" }).click();
  await page.getByText("Unlock your password manager, then try again.").waitFor();
  await profile.context.close();
});

// V-10
test("a wrong setup code is refused with an explanation", async () => {
  const profile = await Profile.open(browser);
  const page = await profile.newPage();
  await page.goto(`${origin}/setup`);
  await page.getByLabel("Setup code").fill("AAAA-AAAA-AAAA-AAAA");
  await page.getByRole("button", { name: "Create passkey" }).click();
  await page.getByRole("alert").getByText("code").waitFor();
  await profile.context.close();
});

// V-10
test("the old passkey stops working once the new one has signed in", async () => {
  const [first, second] = [await Profile.open(browser), await Profile.open(browser)];
  const [oldPage, newPage] = [await first.newPage(), await second.newPage()];
  await setUpPasskey(oldPage);
  await setUpPasskey(newPage);
  await oldPage.waitForURL(`${origin}/login`);
  await oldPage.getByRole("button", { name: "Sign in with passkey" }).click();
  await oldPage.locator("#message:not([hidden])").waitFor();
  await Promise.all([first.context.close(), second.context.close()]);
});

async function iconWidth(address: string): Promise<number> {
  const image = new Image();
  image.src = address;
  await image.decode();
  return image.naturalWidth;
}

test("the icons load before signing in", async () => {
  const profile = await Profile.open(browser);
  const page = await profile.newPage();
  await page.goto(`${origin}/login`);
  for (const kind of ["icon", "apple-touch-icon"]) {
    const address = await page.locator(`link[rel="${kind}"]`).getAttribute("href");
    assert.ok(address, `the page has no ${kind}`);
    assert.ok(await page.evaluate(iconWidth, address) > 0);
  }
  assert.deepEqual(profile.problems, []);
  await profile.context.close();
});
