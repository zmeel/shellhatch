import { Connection } from "./connection.ts";
import type { Attached } from "./connection.ts";
import { nameFromTime } from "./labels.ts";
import { brokenPanel, panels } from "./panels.ts";
import type { Panel } from "./panels.ts";
import type { KnownTerminal } from "./storage.ts";
import type { View } from "./view.ts";

export type TabState = "waiting" | "connecting" | "login" | "shell" | "reconnecting" | "stopped";

export interface TabEvents {
  onChange: () => void;
  /** The terminal is over and nothing needs explaining. */
  onGone: (tab: Tab) => void;
  /** Asks whether the login steps are still valid before connecting again. */
  mayReconnect: () => Promise<boolean>;
}

const longestDelay = 10_000;
/** A connection that lasted this long was a good one. */
const stableAfter = 10_000;

/** One terminal in the tab bar, with or without a connection. */
export class Tab {
  readonly view: View;
  readonly #events: TabEvents;
  state: TabState = "waiting";
  panel: Panel | undefined;
  known: KnownTerminal | undefined;
  #title = "";
  #created = "";
  #ticket = "";
  #failures = 0;
  #attachedAt = 0;
  #connection: Connection | undefined;

  constructor(view: View, events: TabEvents) {
    this.view = view;
    this.#events = events;
  }

  get name(): string {
    if (this.#title !== "" && this.state !== "login") {
      return this.#title;
    }
    return this.known === undefined || this.state === "login"
      ? "New terminal"
      : nameFromTime(this.#created);
  }

  set title(title: string) {
    this.#title = title;
    this.#events.onChange();
  }

  /** A terminal that already runs. It connects once somebody looks at it. */
  expect(terminal: KnownTerminal, created: string): void {
    this.known = terminal;
    this.#created = created;
  }

  connect(ticket = ""): void {
    this.panel = undefined;
    this.#ticket = ticket;
    this.state = this.known === undefined ? "connecting" : "reconnecting";
    this.#connection = this.#openConnection();
    this.#events.onChange();
  }

  /** Forgets the old terminal and starts again with an empty one. */
  restart(): void {
    this.known = undefined;
    this.#title = "";
    this.connect();
  }

  type(text: string): void {
    this.#connection?.type(text);
  }

  resize(): void {
    this.#connection?.resize(this.view.size);
  }

  end(): void {
    if (this.#connection === undefined) {
      this.#events.onGone(this);
    } else {
      this.#connection.endTerminal();
    }
  }

  /** Drops everything on screen, for when the user is no longer signed in. */
  remove(): void {
    const connection = this.#connection;
    this.#connection = undefined;
    this.state = "stopped";
    connection?.close();
    this.view.remove();
  }

  #openConnection(): Connection {
    const { id, key } = this.known ?? { id: "", key: "" };
    const request = { id, key, ticket: this.#ticket, ...this.view.size };
    const connection: Connection = new Connection(request, {
      onAttached: (attached) => { this.#attach(attached); },
      onOutput: (data) => { this.view.show(data); },
      onLive: () => { this.view.endReplay(); },
      onShell: () => { this.#change("shell"); },
      onEnd: (reason) => {
        // An older connection has nothing to say about the current one.
        if (connection === this.#connection) {
          void this.#handleEnd(reason);
        }
      },
    });
    return connection;
  }

  #attach({ id, key, created }: Attached): void {
    this.known = { id, key };
    this.#created = created;
    this.#ticket = "";
    this.#attachedAt = Date.now();
    this.view.startReplay();
    // This also stores the new key, which has to happen before confirming it.
    this.#change("login");
    this.#connection?.confirmKey();
    // The window may have changed size while there was no connection.
    this.resize();
  }

  #change(state: TabState): void {
    this.state = state;
    this.#events.onChange();
  }

  async #handleEnd(reason: string): Promise<void> {
    this.#connection = undefined;
    if (reason === "exited" || reason === "closed") {
      this.#events.onGone(this);
    } else if (["lost", "access-expired", "signed-out"].includes(reason)) {
      await this.#reconnect();
    } else {
      this.#stop(panels[reason] ?? brokenPanel);
    }
  }

  #stop(panel: Panel): void {
    this.panel = panel;
    this.#change("stopped");
  }

  /** Tries again at growing intervals, for as long as it takes. */
  async #reconnect(): Promise<void> {
    this.#change("reconnecting");
    if (Date.now() - this.#attachedAt > stableAfter) {
      this.#attachedAt = Date.now();
      this.#failures = 0;
    }
    const delay = Math.min(longestDelay, 250 * 2 ** this.#failures);
    this.#failures += 1;
    await waitUntilUseful(delay);
    const isWanted = this.#connection === undefined && this.state === "reconnecting";
    if (!isWanted) {
      return;
    }
    if (await this.#events.mayReconnect()) {
      this.connect(this.#ticket);
    } else {
      await this.#reconnect();
    }
  }
}

/** Waits, but not longer than until the network or the user returns. */
async function waitUntilUseful(delay: number): Promise<void> {
  await new Promise<void>((resolve) => {
    const finish = (): void => {
      clearTimeout(timer);
      removeEventListener("online", finish);
      document.removeEventListener("visibilitychange", finish);
      resolve();
    };
    const timer = setTimeout(finish, delay);
    addEventListener("online", finish);
    document.addEventListener("visibilitychange", finish);
  });
}
