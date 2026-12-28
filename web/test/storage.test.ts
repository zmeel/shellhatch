import assert from "node:assert/strict";
import { test } from "node:test";
import { limitTextSize, parseTerminals } from "../src/terminal/storage.ts";

test("stored terminals are restored, and anything else is ignored", () => {
  const known = [{ id: "a", key: "b" }];
  assert.deepEqual(parseTerminals(JSON.stringify(known)), known);
  assert.deepEqual(parseTerminals('[{"id":"a","key":"b"},{"id":1},null,"x"]'), known);
  for (const broken of [null, "", "{", "{}", "7"]) {
    assert.deepEqual(parseTerminals(broken), [], String(broken));
  }
});

test("the text size stays readable", () => {
  assert.equal(limitTextSize(16), 16);
  assert.equal(limitTextSize(3), 10);
  assert.equal(limitTextSize(99), 24);
  assert.equal(limitTextSize(Number.NaN), 14);
  assert.equal(limitTextSize(0), 14);
});
