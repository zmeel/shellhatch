import assert from "node:assert/strict";
import { test } from "node:test";
import {
  arrowKey,
  cleanPaste,
  isHiddenPaste,
  isPasteClick,
  shortcutFor,
  toChunks,
  withControl,
} from "../src/terminal/input.ts";
import type { Click, KeyPress } from "../src/terminal/input.ts";

function press(key: string, held: Partial<KeyPress> = {}): KeyPress {
  return {
    type: "keydown",
    key,
    ctrlKey: true,
    shiftKey: false,
    altKey: false,
    metaKey: false,
    ...held,
  };
}

// V-18
test("Ctrl+C copies a selection, and otherwise goes to the shell", () => {
  assert.equal(shortcutFor(press("c"), true), "copy");
  assert.equal(shortcutFor(press("C", { shiftKey: true }), true), "copy");
  assert.equal(shortcutFor(press("c"), false), "none");
  assert.equal(shortcutFor(press("c", { type: "keyup" }), true), "none");
  assert.equal(shortcutFor(press("c", { ctrlKey: false }), true), "none");
  assert.equal(shortcutFor(press("c", { altKey: true }), true), "none");
});

test("Ctrl+V pastes, with or without a selection", () => {
  assert.equal(shortcutFor(press("v"), false), "paste");
  assert.equal(shortcutFor(press("V", { shiftKey: true }), true), "paste");
});

test("Ctrl+Shift+Space leaves the terminal, Ctrl+Space does not", () => {
  assert.equal(shortcutFor(press(" ", { shiftKey: true }), false), "leave");
  assert.equal(shortcutFor(press(" "), false), "none");
});

function click(details: Partial<Click> = {}): Click {
  return { button: 2, ctrlKey: false, shiftKey: false, pointerType: "mouse", ...details };
}

// V-18
test("only a plain right-click pastes", () => {
  assert.equal(isPasteClick(click(), false), true);
  assert.equal(isPasteClick(click({ button: 0 }), false), false);
  assert.equal(isPasteClick(click({ ctrlKey: true }), false), false);
  assert.equal(isPasteClick(click({ pointerType: "touch" }), false), false);
});

test("a program that uses the mouse gets the right-click, unless Shift is held", () => {
  assert.equal(isPasteClick(click(), true), false);
  assert.equal(isPasteClick(click({ shiftKey: true }), true), true);
});

// V-18
test("a paste keeps its text, tabs and line breaks", () => {
  assert.equal(cleanPaste("one\r\ntwo\rthree\n\tfour é 😀"), "one\ntwo\nthree\n\tfour é 😀");
});

// V-18
test("a paste loses hidden control characters", () => {
  assert.equal(cleanPaste("ls\u001b[201~\nrm -rf ~\n"), "ls[201~\nrm -rf ~\n");
  assert.equal(cleanPaste("a\u0000b\u0003c\u007fd\u009b201~e"), "abcd201~e");
});

// V-18
test("clipboard text from a phone keyboard counts as a paste", () => {
  assert.equal(isHiddenPaste("ls\nrm x"), true);
  assert.equal(isHiddenPaste("a\u001b[201~"), true);
  for (const typed of ["a", "\n", "word ", "é", "😀", null]) {
    assert.equal(isHiddenPaste(typed), false);
  }
});

test("the Ctrl key of the phone layout makes control characters", () => {
  assert.equal(withControl("c"), "\u0003");
  assert.equal(withControl("D"), "\u0004");
  assert.equal(withControl("["), "\u001b");
  assert.equal(withControl("1"), "1");
  assert.equal(withControl("cd"), "cd");
});

test("arrow keys follow the mode of the program", () => {
  assert.equal(arrowKey("up", false), "\u001b[A");
  assert.equal(arrowKey("left", true), "\u001bOD");
});

test("long text is split without losing anything", () => {
  const text = "é".repeat(40_000);
  const chunks = toChunks(text);
  assert.deepEqual(
    chunks.map((chunk) => chunk.length),
    [32_768, 32_768, 14_464],
  );
  assert.equal(Buffer.concat(chunks).toString(), text);
  assert.deepEqual(toChunks(""), []);
});
