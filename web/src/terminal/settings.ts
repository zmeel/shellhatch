import { applyAppearance, loadAppearance, saveAppearance, themes } from "../appearance.ts";
import type { Appearance } from "../appearance.ts";
import { requireElement } from "../shared/page.ts";
import { limitTextSize, loadTextSize, saveTextSize } from "./storage.ts";

export interface SettingsEvents {
  onThemeChange: () => void;
  onTextSize: (size: number) => void;
}

/** Theme, glass and text size. All of it stays in this browser. */
export class Settings {
  readonly #events: SettingsEvents;
  readonly #dialog = requireElement("settings", HTMLDialogElement);
  #appearance: Appearance = loadAppearance();
  textSize = loadTextSize();

  constructor(events: SettingsEvents) {
    this.#events = events;
    this.#connectButtons();
    matchMedia("(prefers-color-scheme: dark)").addEventListener("change", events.onThemeChange);
    this.#show();
  }

  open(): void {
    this.#dialog.showModal();
  }

  #connectButtons(): void {
    onEach("[data-theme-choice]", (button) => {
      const theme = themes.find((known) => known === button.dataset["themeChoice"]);
      this.#change({ theme: theme ?? "system" });
    });
    onEach("[data-glass-choice]", (button) => {
      this.#change({ glass: button.dataset["glassChoice"] === "on" });
    });
    onEach("[data-text-step]", (button) => {
      this.#changeTextSize(Number(button.dataset["textStep"]));
    });
  }

  #change(change: Partial<Appearance>): void {
    this.#appearance = { ...this.#appearance, ...change };
    saveAppearance(this.#appearance);
    applyAppearance(document.documentElement, this.#appearance);
    this.#show();
    this.#events.onThemeChange();
  }

  #changeTextSize(step: number): void {
    this.textSize = limitTextSize(this.textSize + step);
    saveTextSize(this.textSize);
    this.#show();
    this.#events.onTextSize(this.textSize);
  }

  #show(): void {
    const { theme, glass } = this.#appearance;
    markChoice("[data-theme-choice]", "themeChoice", theme);
    markChoice("[data-glass-choice]", "glassChoice", glass ? "on" : "off");
    for (const output of document.querySelectorAll<HTMLOutputElement>("[data-text-size]")) {
      output.value = String(this.textSize);
    }
  }
}

function onEach(selector: string, action: (button: HTMLElement) => void): void {
  for (const button of document.querySelectorAll<HTMLElement>(selector)) {
    button.addEventListener("click", () => { action(button); });
  }
}

function markChoice(selector: string, name: string, chosen: string): void {
  for (const button of document.querySelectorAll<HTMLElement>(selector)) {
    button.ariaPressed = String(button.dataset[name] === chosen);
  }
}
