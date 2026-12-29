import assert from "node:assert/strict";
import { test } from "node:test";
import { parseRefusal, readText } from "../src/shared/api.ts";
import { explain } from "../src/shared/passkey.ts";

test("a refusal carries the message of the server", () => {
  const refusal = parseRefusal('{"code":"refused","message":"Try another passkey."}');
  assert.equal(refusal?.code, "refused");
  assert.equal(explain(refusal), "Try another passkey.");
});

test("an unreadable refusal is not shown as is", () => {
  for (const text of ["", "<html>", "[]", "null", '{"code":"x"}']) {
    assert.equal(parseRefusal(text), undefined, text);
  }
});

test("missing texts are empty", () => {
  assert.equal(readText({ ticket: "a" }, "ticket"), "a");
  assert.equal(readText({ ticket: 1 }, "ticket"), "");
  assert.equal(readText(null, "ticket"), "");
});

test("every error says what to do", () => {
  const cancelled = Object.assign(new Error("internal detail"), { name: "NotAllowedError" });
  assert.match(explain(cancelled), /cancelled.*try again/);
  assert.match(explain(new Error("internal detail")), /^Something unexpected.*Reload/);
});
