import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import type { Size } from "./connection.ts";
import { arrowKey, cleanPaste, isHiddenPaste, shortcutFor } from "./input.ts";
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
      linkHandler: { activate: (_event, address) => { events.onLink(address); } },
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
    // Ahead of xterm.js, which would send control characters along.
    this.element.addEventListener("paste", (event) => { this.#pasteSafely(event); }, true);
    this.element.addEventListener("beforeinput", (event) => { this.#catchHiddenPaste(event); }, true);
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
      void this.#copySelection();
    } else if (shortcut === "leave") {
      event.preventDefault();
      this.#events.onLeave();
    }
    // For "paste" the browser itself has to act, and then sends a paste event.
    return shortcut === "none";
  }

  async #copySelection(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.#terminal.getSelection());
      this.#terminal.clearSelection();
    } catch {
      this.#events.onCopyFailed();
    }
  }
}
