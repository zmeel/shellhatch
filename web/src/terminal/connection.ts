import type { KnownTerminal } from "./storage.ts";
import { toChunks } from "./input.ts";

export interface Size {
  columns: number;
  rows: number;
}

/** Without an id, this asks for a new terminal. */
export interface OpenRequest extends Size {
  id: string;
  key: string;
  ticket: string;
}

export interface Attached extends KnownTerminal {
  created: string;
}

export interface ConnectionEvents {
  onAttached: (attached: Attached) => void;
  onOutput: (data: Uint8Array) => void;
  /** Everything after this is new instead of a replay of old output. */
  onLive: () => void;
  onShell: () => void;
  onEnd: (reason: string) => void;
}

/** One WebSocket to one terminal. It is not reused: reconnecting makes a new one. */
export class Connection {
  readonly #socket: WebSocket;
  readonly #events: ConnectionEvents;

  constructor(request: OpenRequest, events: ConnectionEvents) {
    this.#events = events;
    this.#socket = new WebSocket(`wss://${location.host}/ws/terminal`);
    this.#socket.binaryType = "arraybuffer";
    this.#socket.addEventListener("open", () => {
      this.#send(request);
    });
    this.#socket.addEventListener("message", ({ data }: MessageEvent<unknown>) => {
      this.#receive(data);
    });
    this.#socket.addEventListener("close", (event) => {
      events.onEnd(event.reason === "" ? "lost" : event.reason);
    });
  }

  type(text: string): void {
    if (this.#socket.readyState !== WebSocket.OPEN) {
      return;
    }
    for (const chunk of toChunks(text)) {
      this.#socket.send(chunk);
    }
  }

  resize(size: Size): void {
    this.#send({ type: "resize", ...size });
  }

  /** From here on, the server refuses the previous key. */
  confirmKey(): void {
    this.#send({ type: "key-stored" });
  }

  /** Ends the terminal itself, with everything that runs in it. */
  endTerminal(): void {
    this.#send({ type: "close" });
  }

  /** Leaves the terminal running. */
  close(): void {
    this.#socket.close();
  }

  #send(message: object): void {
    if (this.#socket.readyState === WebSocket.OPEN) {
      this.#socket.send(JSON.stringify(message));
    }
  }

  #receive(data: unknown): void {
    if (data instanceof ArrayBuffer) {
      this.#events.onOutput(new Uint8Array(data));
    } else if (typeof data === "string") {
      this.#announce(JSON.parse(data) as Attached & { type: string });
    }
  }

  #announce(message: Attached & { type: string }): void {
    if (message.type === "attached") {
      const { id, key, created } = message;
      this.#events.onAttached({ id, key, created });
    } else if (message.type === "live") {
      this.#events.onLive();
    } else if (message.type === "shell") {
      this.#events.onShell();
    }
  }
}
