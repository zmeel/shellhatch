import { requireElement } from "../shared/page.ts";
import { icon } from "./elements.ts";
import type { IconName } from "./elements.ts";
import type { Tab, TabState } from "./tab.ts";

interface StatusText {
  icon: IconName;
  text: string;
}

const statusTexts: Record<TabState, StatusText> = {
  waiting: { icon: "key", text: "Waiting for your passkey" },
  connecting: { icon: "key", text: "Connecting to the shell box…" },
  login: {
    icon: "key",
    text: "ShellHatch asks for your shell box login. The password stays hidden.",
  },
  shell: { icon: "check", text: "Connected to shell box" },
  reconnecting: { icon: "alert", text: "Connection lost. Reconnecting…" },
  stopped: { icon: "alert", text: "Not connected" },
};

export interface Notice {
  text: string;
  /** Label and effect of a button, if there is something to do. */
  button?: { label: string; action: () => void };
}

const noticeDuration = 8000;

/** Says how the terminal is doing, or for a moment something more urgent. */
export class StatusBar {
  readonly #status = requireElement("status", HTMLElement);
  readonly #button = requireElement("notice-button", HTMLButtonElement);
  readonly #end = requireElement("status-end", HTMLElement);
  #notice: Notice | undefined;
  #warning: Notice | undefined;
  #tabText: StatusText = { icon: "check", text: "Signed in" };
  #timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    this.#button.addEventListener("click", () => { this.#warning?.button?.action(); });
  }

  showTab(tab: Tab | undefined): void {
    this.#tabText = tab === undefined ? { icon: "check", text: "Signed in" } : statusTexts[tab.state];
    if (tab?.panel !== undefined) {
      this.#tabText = { ...this.#tabText, text: tab.panel.status };
    }
    this.#draw();
  }

  showIdleLimit(minutes: number): void {
    this.#end.textContent = `Signs out after ${String(minutes)} minutes without input`;
  }

  /** Disappears by itself. */
  showNotice(notice: Notice): void {
    clearTimeout(this.#timer);
    this.#notice = notice;
    this.#draw();
    this.#timer = setTimeout(() => { this.#clearNotice(); }, noticeDuration);
  }

  /** Stays until it is cleared. */
  showWarning(warning: Notice): void {
    this.#warning = warning;
    this.#draw();
  }

  clearWarning(): void {
    this.#warning = undefined;
    this.#draw();
  }

  #clearNotice(): void {
    this.#notice = undefined;
    this.#draw();
  }

  #draw(): void {
    const urgent = this.#notice ?? this.#warning;
    const shown: StatusText =
      urgent === undefined ? this.#tabText : { icon: "alert", text: urgent.text };
    // Screen readers announce every change, so nothing changes without a reason.
    if (this.#status.textContent !== shown.text) {
      this.#status.replaceChildren(icon(shown.icon), shown.text);
    }
    this.#button.hidden = urgent?.button === undefined;
    this.#button.textContent = urgent?.button?.label ?? "";
    this.#end.hidden = urgent !== undefined;
  }
}
