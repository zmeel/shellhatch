import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import type { Size } from "./connection.ts";
import { arrowKey, cleanPaste, isHiddenPaste, isPasteClick, shortcutFor } from "./input.ts";
import type { Arrow } from "./input.ts";
import { cleanTitle } from "./labels.ts";
import { readTheme } from "./theme.ts";

export interface ViewEvents {
  onInput: (text: string) => void;
  onResize: (size: Size) => void;
  onTitle: (title: string) => void;
  onLink: (address: string) => void;
  onLeave: () => void;
  onCopyFailed: () => void;
  onPasteFailed: () => void;
}

Terminal.strings.promptLabel = "Terminal. Press Control, Shift and Space to leave it.";

/** The text area of one terminal: xterm.js with our rules around it. */
export class View {
  readonly element = document.createElement("div");
  readonly #terminal: Terminal;
  readonly #fit = new FitAddon();
  readonly #events: ViewEvents;
  /** While old output is replayed, answers to its questions must not be sent. */
  #isReplaying = true;

  constructor(events: ViewEvents, textSize: number) {
    this.#events = events;
    this.element.className = "terminal-text";
    this.#terminal = new Terminal({
      fontFamily: getComputedStyle(document.documentElement).getPropertyValue("--font-terminal"),
      fontSize: textSize,
      lineHeight: 1.2,
      scrollback: 5000,
      minimumContrastRatio: 4.5,
      theme: readTheme(),
      linkHandler: { activate: (event, address) => { this.#followLink(event, address); } },
      // Would replace the clipboard just before a right-click pastes it.
      rightClickSelectsWord: false,
    });
    this.#terminal.loadAddon(this.#fit);
    this.#terminal.attachCustomKeyEventHandler((event) => this.#allowKey(event));
    this.#connectEvents();
  }

  /** Needs the element to be on the page already. */
  open(): void {
    this.#terminal.open(this.element);
  }

  get size(): Size {
    return { columns: this.#terminal.cols, rows: this.#terminal.rows };
  }

  fit(): void {
    this.#fit.fit();
  }

  matchSize(size: Size): void {
    this.#terminal.resize(size.columns, size.rows);
  }

  startReplay(): void {
    this.#isReplaying = true;
    this.#terminal.reset();
  }

  /** Waits until xterm.js has really handled the old output. */
  endReplay(): void {
    this.#terminal.write("", () => {
      this.#isReplaying = false;
    });
  }

  show(output: Uint8Array): void {
    this.#terminal.write(output);
  }

  paste(text: string): void {
    this.#terminal.paste(cleanPaste(text));
  }

  /**
   * For a button or right-click, where the browser sends no paste event. Safari
   * first asks with a small button, and takes a moved focus for a refusal. So the
   * focus has to wait for the answer.
   */
  async pasteClipboard(): Promise<void> {
    try {
      this.paste(await navigator.clipboard.readText());
      this.focus();
    } catch {
      this.#events.onPasteFailed();
    }
  }

  pressArrow(direction: Arrow): void {
    this.press(arrowKey(direction, this.#terminal.modes.applicationCursorKeysMode));
  }

  press(keys: string): void {
    this.#terminal.input(keys);
  }

  focus(): void {
    this.#terminal.focus();
  }

  setTextSize(size: number): void {
    this.#terminal.options.fontSize = size;
  }

  updateTheme(): void {
    this.#terminal.options.theme = readTheme();
  }

  remove(): void {
    this.#terminal.dispose();
    this.element.remove();
  }

  #connectEvents(): void {
    this.#terminal.onData((text) => {
      if (!this.#isReplaying) {
        this.#events.onInput(text);
      }
    });
    this.#terminal.onResize(({ cols, rows }) => {
      this.#events.onResize({ columns: cols, rows });
    });
    this.#terminal.onTitleChange((title) => {
      this.#events.onTitle(cleanTitle(title));
    });
    this.element.addEventListener("mousedown", (event) => { this.#copyOnRelease(event); });
    this.element.addEventListener("contextmenu", (event) => { this.#pasteOnClick(event); }, true);
    // Ahead of xterm.js, which would send control characters along.
    this.element.addEventListener("paste", (event) => { this.#pasteSafely(event); }, true);
    this.element.addEventListener("beforeinput", (event) => { this.#catchHiddenPaste(event); }, true);
  }

  /**
   * The mouse may be released anywhere. xterm.js has an event for selections too,
   * but stays silent when new text is selected in the same place as before.
   */
  #copyOnRelease(event: MouseEvent): void {
    if (event.button === 0) {
      document.addEventListener("mouseup", () => { void this.#copySelection(); }, { once: true });
    }
  }

  /** xterm.js also reports links that were clicked with another button. */
  #followLink(event: MouseEvent, address: string): void {
    if (event.button === 0) {
      this.#events.onLink(address);
    }
  }

  #pasteOnClick(event: PointerEvent): void {
    if (isPasteClick(event, this.#terminal.modes.mouseTrackingMode !== "none")) {
      event.preventDefault();
      event.stopPropagation();
      void this.pasteClipboard();
    }
  }

  #pasteSafely(event: ClipboardEvent): void {
    event.preventDefault();
    event.stopPropagation();
    this.paste(event.clipboardData?.getData("text/plain") ?? "");
  }

  #catchHiddenPaste(event: InputEvent): void {
    if (isHiddenPaste(event.data)) {
      event.preventDefault();
      this.paste(event.data);
    }
  }

  #allowKey(event: KeyboardEvent): boolean {
    const shortcut = shortcutFor(event, this.#terminal.hasSelection());
    if (shortcut === "copy") {
      event.preventDefault();
      void this.#copySelection().then(() => { this.#terminal.clearSelection(); });
    } else if (shortcut === "leave") {
      event.preventDefault();
      this.#events.onLeave();
    }
    // For "paste" the browser itself has to act, and then sends a paste event.
    return shortcut === "none";
  }

  async #copySelection(): Promise<void> {
    if (!this.#terminal.hasSelection()) {
      return;
    }
    try {
      await navigator.clipboard.writeText(this.#terminal.getSelection());
    } catch {
      this.#events.onCopyFailed();
    }
  }
}
