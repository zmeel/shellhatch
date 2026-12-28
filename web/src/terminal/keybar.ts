import { requireElement } from "../shared/page.ts";
import { withControl } from "./input.ts";
import type { Arrow } from "./input.ts";
import type { View } from "./view.ts";

export interface KeyBarEvents {
  onPasteFailed: () => void;
}

const keys: Record<string, string> = { escape: "\u001b", tab: "\t" };

/** The keys that a phone keyboard lacks. */
export class KeyBar {
  readonly #activeView: () => View | undefined;
  readonly #events: KeyBarEvents;
  readonly #control: HTMLButtonElement;
  #holdsControl = false;

  constructor(activeView: () => View | undefined, events: KeyBarEvents) {
    this.#activeView = activeView;
    this.#events = events;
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
    if (key === "control") {
      this.#holdControl(!this.#holdsControl);
    } else if (key === "paste") {
      void this.#paste();
    } else if (key in keys) {
      view?.press(keys[key] ?? "");
    } else {
      view?.pressArrow(key as Arrow);
    }
    view?.focus();
  }

  #holdControl(isHeld: boolean): void {
    this.#holdsControl = isHeld;
    this.#control.ariaPressed = String(isHeld);
  }

  async #paste(): Promise<void> {
    try {
      this.#activeView()?.paste(await navigator.clipboard.readText());
    } catch {
      this.#events.onPasteFailed();
    }
  }
}
