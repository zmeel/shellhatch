import { icon } from "./elements.ts";
import type { Tab } from "./tab.ts";

export interface TabBarEvents {
  onSelect: (tab: Tab) => void;
  onClose: (tab: Tab) => void;
}

interface Entry {
  element: HTMLElement;
  name: HTMLButtonElement;
  close: HTMLButtonElement;
}

/** Draws the tabs. It keeps existing buttons, so that the focus stays put. */
export class TabBar {
  readonly #container: HTMLElement;
  readonly #events: TabBarEvents;
  readonly #entries = new Map<Tab, Entry>();

  constructor(container: HTMLElement, events: TabBarEvents) {
    this.#container = container;
    this.#events = events;
  }

  update(tabs: Tab[], active: Tab | undefined): void {
    for (const [tab, entry] of this.#entries) {
      if (!tabs.includes(tab)) {
        entry.element.remove();
        this.#entries.delete(tab);
      }
    }
    for (const tab of tabs) {
      this.#updateEntry(this.#entries.get(tab) ?? this.#add(tab), tab, tab === active);
    }
  }

  focus(tab: Tab): void {
    this.#entries.get(tab)?.name.focus();
  }

  #updateEntry(entry: Entry, tab: Tab, isActive: boolean): void {
    if (isActive && entry.name.ariaCurrent !== "true") {
      entry.element.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
    entry.element.classList.toggle("tab-active", isActive);
    entry.name.ariaCurrent = String(isActive);
    entry.name.textContent = tab.name;
    entry.close.ariaLabel = `Close ${tab.name}`;
  }

  #add(tab: Tab): Entry {
    const element = document.createElement("div");
    element.className = "tab";
    const name = this.#button("tab-name", () => { this.#events.onSelect(tab); });
    const close = this.#button("tab-close", () => { this.#events.onClose(tab); });
    close.append(icon("close"));
    element.append(name, close);
    this.#container.append(element);
    const entry = { element, name, close };
    this.#entries.set(tab, entry);
    return entry;
  }

  #button(className: string, action: () => void): HTMLButtonElement {
    const button = document.createElement("button");
    button.type = "button";
    button.className = className;
    button.addEventListener("click", action);
    return button;
  }
}
