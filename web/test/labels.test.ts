import assert from "node:assert/strict";
import { test } from "node:test";
import { cleanLink, cleanTitle, nameFromTime } from "../src/terminal/labels.ts";

// V-17
test("titles from programs become short, plain text", () => {
  assert.equal(cleanTitle("me@web-1: ~"), "me@web-1: ~");
  assert.equal(cleanTitle("  a\u0007\u001b\n b\u202e\u2066c\u200b "), "a bc");
  assert.equal(cleanTitle("<img src=x>"), "<img src=x>");
  assert.equal(Array.from(cleanTitle("😀".repeat(500))).length, 60);
  assert.equal(cleanTitle("\u202e"), "");
});

// V-17
test("only normal web addresses can be opened", () => {
  assert.equal(cleanLink("https://example.com/a?b#c"), "https://example.com/a?b#c");
  assert.equal(cleanLink("HTTP://EXAMPLE.com"), "http://example.com/");
  const refused = [
    "javascript:alert(1)",
    "data:text/html,x",
    "file:///etc/passwd",
    "ssh://server",
    "example.com",
    "",
    "https://bank.example@evil.example/",
    `https://example.com/${"x".repeat(2000)}`,
  ];
  for (const address of refused) {
    assert.equal(cleanLink(address), undefined, address);
  }
});

// V-17
test("a link that looks like another site shows its real address", () => {
  assert.equal(cleanLink("https://аpple.com/"), "https://xn--pple-43d.com/");
});

test("a terminal without a title is named after its start time", () => {
  assert.match(nameFromTime("2026-12-28T08:02:00Z"), /^Terminal from \d\d:\d\d$/);
  assert.equal(nameFromTime("nonsense"), "Terminal");
});
