import { explain, usePasskey } from "../shared/passkey.ts";
import { requireElement } from "../shared/page.ts";
import { Cover } from "./cover.ts";
import { emptyPanel, panels } from "./panels.ts";
import type { Panel, PanelAction } from "./panels.ts";
import type { StatusBar } from "./statusbar.ts";
import { saveTerminals } from "./storage.ts";
import type { KnownTerminal } from "./storage.ts";
import { Tab } from "./tab.ts";
import { TabBar } from "./tabbar.ts";
import { View } from "./view.ts";

export interface WorkspaceOptions {
  status: StatusBar;
  textSize: () => number;
  /** Changes what is typed before it is sent, for the extra keys on a phone. */
  applyKeys: (typed: string) => string;
  mayReconnect: () => Promise<boolean>;
  onLink: (address: string) => void;
}

/** A terminal that the server says is running. */
export interface RunningTerminal {
  id: string;
  created: string;
}

/** The server accepts a passkey ticket for two minutes. */
const ticketLifetime = 110_000;

/** All tabs, and which one is in view. */
export class Workspace {
  readonly #options: WorkspaceOptions;
  readonly #views = requireElement("views", HTMLElement);
  readonly #cover = new Cover((action) => { void this.#act(action); });
  readonly #bar: TabBar;
  #tabs: Tab[] = [];
  #active: Tab | undefined;
  #ticket = "";
  /** Covers everything, whichever tab is in view. */
  #lock: Panel | undefined;

  constructor(options: WorkspaceOptions) {
    this.#options = options;
    this.#bar = new TabBar(requireElement("tabs", HTMLElement), {
      onSelect: (tab) => { this.select(tab); },
      onClose: (tab) => { tab.end(); },
    });
    new ResizeObserver(() => { this.#fitActive(); }).observe(this.#views);
  }

  get activeView(): View | undefined {
    return this.#active?.view;
  }

  /** Shows what was open in this tab, and offers what is open elsewhere. */
  restore(running: RunningTerminal[], known: KnownTerminal[], ticket: string): void {
    this.#keepTicket(ticket);
    const keys = new Map(known.map(({ id, key }) => [id, key]));
    // Terminals of this tab come first, in the order they had.
    const own = known.flatMap(({ id }) => running.filter((terminal) => terminal.id === id));
    const others = running.filter(({ id }) => !keys.has(id));
    for (const { id, created } of [...own, ...others]) {
      this.#addTab().expect({ id, key: keys.get(id) ?? "" }, created);
    }
    const first = this.#tabs[0];
    if (first === undefined) {
      this.openNew();
      return;
    }
    this.select(first);
    this.#tabs.filter((tab) => tab.known?.key !== "").forEach((tab) => { this.#wake(tab); });
  }

  openNew(): void {
    const tab = this.#addTab();
    this.#activate(tab);
    tab.connect();
  }

  select(tab: Tab): void {
    this.#activate(tab);
    this.#wake(tab);
  }

  setTextSize(size: number): void {
    this.#tabs.forEach((tab) => { tab.view.setTextSize(size); });
    this.#fitActive();
  }

  updateTheme(): void {
    this.#tabs.forEach((tab) => { tab.view.updateTheme(); });
  }

  /** For when it is too early to say anything about terminals. */
  showProblem(panel: Panel): void {
    if (this.#lock === undefined) {
      this.lock(panel);
    }
  }

  /** Removes every terminal from the page. The server keeps them for a while. */
  lock(panel: Panel): void {
    this.#lock = panel;
    this.#tabs.forEach((tab) => { tab.remove(); });
    this.#tabs = [];
    this.#active = undefined;
    this.#ticket = "";
    this.#draw();
  }

  #addTab(): Tab {
    const tab: Tab = new Tab(this.#createView(() => tab), {
      onChange: () => { this.#draw(); },
      onGone: (gone) => { this.#drop(gone); },
      mayReconnect: this.#options.mayReconnect,
    });
    // Only now, because the view passes a new size on to its tab.
    tab.view.matchSize(this.activeView?.size ?? tab.view.size);
    this.#tabs.push(tab);
    return tab;
  }

  #createView(tab: () => Tab): View {
    const { status, textSize, applyKeys, onLink } = this.#options;
    const view = new View({
      onInput: (text) => { tab().type(applyKeys(text)); },
      onResize: () => { tab().resize(); },
      onTitle: (title) => { tab().title = title; },
      onLink,
      onLeave: () => { this.#bar.focus(tab()); },
      onCopyFailed: () => {
        status.showNotice({ text: "The browser did not allow copying. Allow clipboard access for this site." });
      },
      onPasteFailed: () => {
        status.showNotice({ text: "Nothing was pasted. Try again and allow it when the browser asks, or paste with your keyboard." });
      },
    }, textSize());
    this.#views.append(view.element);
    view.open();
    return view;
  }

  #activate(tab: Tab): void {
    this.#active = tab;
    this.#draw();
    this.#fitActive();
    if (tab.panel === undefined) {
      tab.view.focus();
    }
  }

  /** Connects a terminal that is only known by name so far. */
  #wake(tab: Tab): void {
    if (tab.state !== "waiting") {
      return;
    }
    if (tab.known?.key === "" && this.#ticket === "") {
      tab.panel = panels["passkey-needed"];
      this.#draw();
    } else {
      tab.connect(this.#ticket);
    }
  }

  #drop(gone: Tab): void {
    const index = this.#tabs.indexOf(gone);
    this.#tabs = this.#tabs.filter((tab) => tab !== gone);
    gone.remove();
    const next = this.#tabs[Math.min(index, this.#tabs.length - 1)];
    if (gone !== this.#active) {
      this.#draw();
    } else if (next === undefined) {
      this.#active = undefined;
      this.#draw();
    } else {
      this.select(next);
    }
  }

  #draw(): void {
    for (const tab of this.#tabs) {
      tab.view.element.hidden = tab !== this.#active;
      tab.view.element.inert = tab.panel !== undefined;
    }
    this.#bar.update(this.#tabs, this.#active);
    this.#cover.show(this.#lock ?? (this.#active === undefined ? emptyPanel : this.#active.panel));
    this.#options.status.showTab(this.#active);
    document.title = `${this.#active?.name ?? "Terminal"} – ShellHatch`;
    if (this.#lock === undefined) {
      saveTerminals(this.#tabs.flatMap(({ known }) => (known === undefined || known.key === "" ? [] : [known])));
    }
  }

  #fitActive(): void {
    this.activeView?.fit();
  }

  #keepTicket(ticket: string): void {
    this.#ticket = ticket;
    setTimeout(() => { this.#ticket = this.#ticket === ticket ? "" : this.#ticket; }, ticketLifetime);
  }

  async #act(action: PanelAction): Promise<void> {
    const actions: Record<PanelAction, () => void | Promise<void>> = {
      reload: () => { location.reload(); },
      "new-terminal": () => { this.openNew(); },
      retry: () => { this.#active?.restart(); },
      "close-terminal": () => { this.#active?.end(); },
      "use-passkey": () => this.#confirm(),
    };
    await actions[action]();
    this.activeView?.focus();
  }

  async #confirm(): Promise<void> {
    const tab = this.#active;
    try {
      this.#keepTicket(await usePasskey("confirm"));
      tab?.connect(this.#ticket);
    } catch (error) {
      this.#cover.showError(explain(error));
    }
  }
}
