import { get, post } from "../shared/api.ts";
import { explain } from "../shared/passkey.ts";
import { requireElement } from "../shared/page.ts";
import { takeTicket } from "../shared/ticket.ts";
import { KeyBar } from "./keybar.ts";
import { cleanLink } from "./labels.ts";
import { panels, startPanel } from "./panels.ts";
import type { Panel } from "./panels.ts";
import { Presence } from "./presence.ts";
import type { SessionStatus } from "./presence.ts";
import { Settings } from "./settings.ts";
import { StatusBar } from "./statusbar.ts";
import { loadTerminals } from "./storage.ts";
import { allowTerminalStyles } from "./styles.ts";
import { Workspace } from "./workspace.ts";
import type { RunningTerminal } from "./workspace.ts";

const status = new StatusBar();
const linkDialog = requireElement("link-dialog", HTMLDialogElement);
const linkAddress = requireElement("link-address", HTMLElement);

const settings = new Settings({
  onThemeChange: () => { workspace.updateTheme(); },
  onTextSize: (size) => { workspace.setTextSize(size); },
});
const presence = new Presence({
  onStatus: ({ idleMinutes, remainingSeconds }) => {
    status.showIdleLimit(idleMinutes);
    if (remainingSeconds > 120) {
      status.clearWarning();
    }
  },
  onWarning: warn,
  onSignedOut: leave,
  onAccessExpired: () => { lock(panels["access-expired"] ?? startPanel); },
});
const workspace: Workspace = new Workspace({
  status,
  textSize: () => settings.textSize,
  applyKeys: (typed) => keyBar.apply(typed),
  mayReconnect: () => presence.beat(),
  onLink: askAboutLink,
});
const keyBar: KeyBar = new KeyBar(() => workspace.activeView, {
  onPasteFailed: () => {
    status.showNotice({ text: "The browser did not allow pasting. Allow clipboard access for this site." });
  },
});

/** The terminals go first, so that nobody can read them on the way out. */
function leave(): void {
  lock(startPanel);
  location.replace("/login");
}

function lock(panel: Panel): void {
  presence.stop();
  workspace.lock(panel);
}

function warn({ extendable }: SessionStatus): void {
  if (extendable) {
    status.showWarning({
      text: "You will be signed out in 2 minutes.",
      button: { label: "Stay signed in", action: () => { void presence.beat(); } },
    });
  } else {
    status.showWarning({
      text: "You will be signed out in 2 minutes. Sign in again to continue your terminals.",
    });
  }
}

/** The text of a link can say anything, so this shows where it really goes. */
function askAboutLink(address: string): void {
  const clean = cleanLink(address);
  if (clean === undefined) {
    status.showNotice({ text: "This link was not opened, because it is not a normal web address." });
    return;
  }
  linkAddress.textContent = clean;
  linkDialog.showModal();
}

async function logOut(): Promise<void> {
  try {
    await post("/api/logout");
    leave();
    sessionStorage.clear();
  } catch (error) {
    status.showNotice({ text: `You are not logged out. ${explain(error)}` });
  }
}

function onClick(id: string, action: () => void): void {
  requireElement(id, HTMLElement).addEventListener("click", action);
}

function connectButtons(): void {
  onClick("new-terminal", () => { workspace.openNew(); });
  onClick("open-settings", () => { settings.open(); });
  onClick("log-out", () => { void logOut(); });
  onClick("open-link", () => {
    window.open(linkAddress.textContent, "_blank", "noopener,noreferrer");
  });
}

/** Phones draw their keyboard over the page. This keeps the prompt in sight. */
function followKeyboard(): void {
  const viewport = visualViewport;
  viewport?.addEventListener("resize", () => {
    document.body.style.height = `${String(viewport.height)}px`;
  });
}

async function start(): Promise<void> {
  try {
    if (await presence.beat()) {
      const running = (await get("/api/terminals")) as RunningTerminal[];
      workspace.restore(running, loadTerminals(), takeTicket());
      presence.start();
    } else {
      workspace.showProblem(startPanel);
    }
  } catch {
    workspace.showProblem(startPanel);
  }
}

// A page from the back button would show old terminal content.
addEventListener("pageshow", (event) => {
  if (event.persisted) {
    location.reload();
  }
});
allowTerminalStyles(requireElement("styles", HTMLLinkElement).nonce);
connectButtons();
followKeyboard();
void start();
