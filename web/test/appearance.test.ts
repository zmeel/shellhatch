import assert from "node:assert/strict";
import { test } from "node:test";
import { applyAppearance, defaultAppearance, parseAppearance } from "../src/appearance.ts";

function fakeRoot(dataset: DOMStringMap): HTMLElement {
  return { dataset } as HTMLElement;
}

test("a stored appearance is restored", () => {
  assert.deepEqual(parseAppearance('{"theme":"dark","glass":false}'), {
    theme: "dark",
    glass: false,
  });
});

test("missing, broken or unexpected values fall back to the default", () => {
  const unusable = [null, "", "{", "null", "7", '"dark"', '{"theme":"neon","glass":"no"}'];
  for (const stored of unusable) {
    assert.deepEqual(parseAppearance(stored), defaultAppearance, String(stored));
  }
});

test("a chosen theme and glass setting are put on the page", () => {
  const dataset: DOMStringMap = {};
  applyAppearance(fakeRoot(dataset), { theme: "light", glass: false });
  assert.deepEqual(dataset, { theme: "light", glass: "off" });
});

test("the system theme removes an earlier choice", () => {
  const dataset: DOMStringMap = { theme: "dark" };
  applyAppearance(fakeRoot(dataset), defaultAppearance);
  assert.deepEqual(dataset, { glass: "on" });
});
