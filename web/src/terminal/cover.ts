import { requireElement } from "../shared/page.ts";
import { icon, paragraph } from "./elements.ts";
import type { Panel, PanelAction, PanelButton } from "./panels.ts";

/** The panel that covers a terminal when something needs attention first. */
export class Cover {
  readonly #cover = requireElement("cover", HTMLElement);
  readonly #title = requireElement("cover-title", HTMLElement);
  readonly #text = requireElement("cover-text", HTMLElement);
  readonly #error = requireElement("cover-error", HTMLElement);
  readonly #buttons = requireElement("cover-buttons", HTMLElement);
  readonly #onAction: (action: PanelAction) => void;
  #shown: Panel | undefined;

  constructor(onAction: (action: PanelAction) => void) {
    this.#onAction = onAction;
  }

  show(panel: Panel | undefined): void {
    if (panel === this.#shown) {
      return;
    }
    this.#shown = panel;
    this.#cover.hidden = panel === undefined;
    this.showError("");
    if (panel !== undefined) {
      this.#fill(panel);
    }
  }

  showError(message: string): void {
    this.#error.textContent = message;
    this.#error.hidden = message === "";
  }

  #fill(panel: Panel): void {
    this.#title.textContent = panel.title;
    this.#text.replaceChildren(...panel.paragraphs.map(paragraph));
    const last = panel.buttons.at(-1);
    this.#buttons.replaceChildren(
      ...panel.buttons.map((button) => this.#button(button, button === last)),
    );
    // Not a button: whoever is still typing would press it by accident.
    this.#title.focus();
  }

  #button({ label, action }: PanelButton, isMain: boolean): HTMLButtonElement {
    const button = document.createElement("button");
    button.type = "button";
    button.className = isMain ? "button button-main" : "button";
    if (action === "use-passkey") {
      button.append(icon("key"));
    }
    button.append(label);
    button.addEventListener("click", () => { this.#onAction(action); });
    return button;
  }
}
