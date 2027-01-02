import { requireElement } from "../shared/page.ts";
import { withControl } from "./input.ts";
import type { Arrow } from "./input.ts";
import type { View } from "./view.ts";

const keys: Record<string, string> = { escape: "\u001b", tab: "\t" };

/** The keys that a phone keyboard lacks. */
export class KeyBar {
  readonly #activeView: () => View | undefined;
  readonly #control: HTMLButtonElement;
  #holdsControl = false;

  constructor(activeView: () => View | undefined) {
    this.#activeView = activeView;
    this.#control = requireElement("key-control", HTMLButtonElement);
    const bar = requireElement("keybar", HTMLElement);
    // Keeps the focus in the terminal, so the phone keyboard stays open.
    bar.addEventListener("pointerdown", (event) => { event.preventDefault(); });
    bar.addEventListener("mousedown", (event) => { event.preventDefault(); });
    for (const button of bar.querySelectorAll<HTMLElement>("[data-key]")) {
      button.addEventListener("click", () => { this.#press(button.dataset["key"] ?? ""); });
    }
  }

  /** Applies a Ctrl key that was tapped just before. */
  apply(typed: string): string {
    if (!this.#holdsControl) {
      return typed;
    }
    this.#holdControl(false);
    return withControl(typed);
  }

  #press(key: string): void {
    const view = this.#activeView();
    if (view === undefined) {
      return;
    }
    if (key === "paste") {
      // Takes the focus itself, once the browser allows it.
      void view.pasteClipboard();
      return;
    }
    if (key === "control") {
      this.#holdControl(!this.#holdsControl);
    } else if (key in keys) {
      view.press(keys[key] ?? "");
    } else {
      view.pressArrow(key as Arrow);
    }
    view.focus();
  }

  #holdControl(isHeld: boolean): void {
    this.#holdsControl = isHeld;
    this.#control.ariaPressed = String(isHeld);
  }
}
