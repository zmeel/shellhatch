import { accessExpiredCode, post, ServerError } from "../shared/api.ts";

/** How long the session still lasts, according to the server. */
export interface SessionStatus {
  remainingSeconds: number;
  /** False when doing something no longer helps. */
  extendable: boolean;
  idleMinutes: number;
}

export interface PresenceEvents {
  onStatus: (status: SessionStatus) => void;
  onWarning: (status: SessionStatus) => void;
  onSignedOut: () => void;
  onAccessExpired: () => void;
}

const beatInterval = 60_000;
const warningSeconds = 120;

/**
 * Tells the server that this page is still here, and whether the user did
 * something. Terminal output never counts, so a busy but unattended terminal
 * still leads to signing out.
 */
export class Presence {
  readonly #events: PresenceEvents;
  #isActive = true;
  #current: Promise<boolean> | undefined;
  #beatTimer: ReturnType<typeof setInterval> | undefined;
  #warningTimer: ReturnType<typeof setTimeout> | undefined;
  #expiryTimer: ReturnType<typeof setTimeout> | undefined;

  constructor(events: PresenceEvents) {
    this.#events = events;
  }

  start(): void {
    for (const type of ["keydown", "pointerdown", "paste"]) {
      document.addEventListener(type, () => { this.#isActive = true; }, true);
    }
    this.#beatTimer = setInterval(() => { void this.beat(); }, beatInterval);
  }

  stop(): void {
    clearInterval(this.#beatTimer);
    clearTimeout(this.#warningTimer);
    clearTimeout(this.#expiryTimer);
  }

  /** Returns whether all login steps are still valid. */
  async beat(): Promise<boolean> {
    this.#current ??= this.#send();
    try {
      return await this.#current;
    } finally {
      this.#current = undefined;
    }
  }

  async #send(): Promise<boolean> {
    const active = this.#isActive;
    this.#isActive = false;
    try {
      this.#handleStatus((await post("/api/heartbeat", { active })) as SessionStatus);
      return true;
    } catch (error) {
      this.#isActive ||= active;
      this.#handleError(error);
      return false;
    }
  }

  #handleStatus(status: SessionStatus): void {
    clearTimeout(this.#warningTimer);
    clearTimeout(this.#expiryTimer);
    this.#events.onStatus(status);
    const untilWarning = Math.max(0, status.remainingSeconds - warningSeconds) * 1000;
    this.#warningTimer = setTimeout(() => { this.#warn(status); }, untilWarning);
    const untilExpiry = (status.remainingSeconds + 1) * 1000;
    this.#expiryTimer = setTimeout(() => { void this.#expire(); }, untilExpiry);
  }

  /** Without a connection the server cannot tell that the time is up. */
  async #expire(): Promise<void> {
    if (!(await this.beat())) {
      this.#events.onSignedOut();
    }
  }

  /** Someone who is busy right now needs no warning. */
  #warn(status: SessionStatus): void {
    if (this.#isActive && status.extendable) {
      void this.beat();
    } else {
      this.#events.onWarning(status);
    }
  }

  #handleError(error: unknown): void {
    const code = error instanceof ServerError ? error.code : "";
    if (code === "signed_out") {
      this.#events.onSignedOut();
    } else if (code === accessExpiredCode) {
      this.#events.onAccessExpired();
    }
  }
}
