/** What the keyboard shortcuts for the clipboard should do. */
export type Shortcut = "copy" | "paste" | "leave" | "none";

export type KeyPress = Pick<KeyboardEvent, "type" | "key" | "ctrlKey" | "shiftKey" | "altKey" | "metaKey">;

/**
 * Ctrl+C copies when text is selected. Otherwise it goes to the shell, which
 * stops the running program.
 */
export function shortcutFor(press: KeyPress, hasSelection: boolean): Shortcut {
  if (press.type !== "keydown" || !holdsOnlyControl(press)) {
    return "none";
  }
  switch (press.key.toLowerCase()) {
    case "v":
      return "paste";
    case "c":
      return hasSelection ? "copy" : "none";
    case " ":
      // Programs use the Tab key, so the keyboard needs another way out.
      return press.shiftKey ? "leave" : "none";
    default:
      return "none";
  }
}

/** Shift may be held as well. */
function holdsOnlyControl(press: KeyPress): boolean {
  return press.ctrlKey && !press.altKey && !press.metaKey;
}

export type Click = Pick<PointerEvent, "button" | "ctrlKey" | "shiftKey" | "pointerType">;

/**
 * A right-click pastes, like in PuTTY. A long press on a touch screen also asks
 * for a menu, but nobody expects that to paste. With Ctrl, the menu of the
 * browser stays available. Programs that use the mouse get the click themselves,
 * unless Shift is held.
 */
export function isPasteClick(click: Click, programUsesMouse: boolean): boolean {
  const isPlainRightClick = click.button === 2 && !click.ctrlKey && click.pointerType !== "touch";
  return isPlainRightClick && (click.shiftKey || !programUsesMouse);
}

/**
 * Removes control characters, except tabs and line breaks. Among them is the
 * escape character, with which hidden text could end the paste early and run
 * the rest as a command.
 */
export function cleanPaste(text: string): string {
  return text.replace(/\r\n?/g, "\n").replace(/[^\P{Cc}\t\n]/gu, "");
}

/**
 * Phone keyboards can insert text from the clipboard as if it was typed. A
 * person types one character at a time, and never a hidden one within a word.
 */
export function isHiddenPaste(inserted: string | null): inserted is string {
  return inserted !== null && inserted.length > 1 && /\p{Cc}/u.test(inserted);
}

/** Combines the Ctrl key of the phone layout with the next character. */
export function withControl(typed: string): string {
  const code = typed.toUpperCase().codePointAt(0) ?? 0;
  const isControl = typed.length === 1 && code >= 0x40 && code <= 0x5f;
  return isControl ? String.fromCodePoint(code & 0x1f) : typed;
}

const arrowLetters = { up: "A", down: "B", right: "C", left: "D" } as const;
export type Arrow = keyof typeof arrowLetters;

/** Full-screen programs can ask for another kind of arrow keys. */
export function arrowKey(direction: Arrow, applicationMode: boolean): string {
  return `\u001b${applicationMode ? "O" : "["}${arrowLetters[direction]}`;
}

const chunkBytes = 32 * 1024;

/** The server refuses large messages, so a long paste goes in pieces. */
export function toChunks(text: string): Uint8Array<ArrayBuffer>[] {
  const bytes = new TextEncoder().encode(text);
  const count = Math.ceil(bytes.length / chunkBytes);
  return Array.from({ length: count }, (_, index) =>
    bytes.slice(index * chunkBytes, (index + 1) * chunkBytes),
  );
}
