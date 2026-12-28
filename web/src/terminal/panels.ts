export type PanelAction =
  | "new-terminal"
  | "use-passkey"
  | "retry"
  | "close-terminal"
  | "reload";

export interface PanelButton {
  label: string;
  action: PanelAction;
}

export interface Panel {
  title: string;
  /** Words between backticks are shown as code. */
  paragraphs: string[];
  /** The last button is the main one. */
  buttons: PanelButton[];
  status: string;
}

const newTerminal: PanelButton = { label: "New terminal", action: "new-terminal" };
const retry: PanelButton = { label: "Try again", action: "retry" };
const close: PanelButton = { label: "Close terminal", action: "close-terminal" };

export const emptyPanel: Panel = {
  title: "No terminal open",
  paragraphs: ["Open a new one to continue."],
  buttons: [newTerminal],
  status: "Signed in",
};

/** What to show when a connection ends for one of the reasons the server gives. */
export const panels: Record<string, Panel> = {
  "passkey-needed": {
    title: "Confirm with your passkey",
    paragraphs: [
      "This terminal was opened in another browser or tab. Confirm that it is you to continue here. It then disconnects there.",
    ],
    buttons: [newTerminal, { label: "Use passkey", action: "use-passkey" }],
    status: "Waiting for your passkey",
  },
  "taken-over": {
    title: "This terminal continued elsewhere",
    paragraphs: [
      "It was opened in another browser or tab, with your passkey or a copy of this tab.",
      "Was that not you? Then log out, which closes all terminals.",
    ],
    buttons: [newTerminal, { label: "Continue here", action: "use-passkey" }],
    status: "Open elsewhere",
  },
  "access-expired": {
    title: "Sign in at Cloudflare again",
    paragraphs: ["Your sign-in there has expired. Your terminals wait for you for a while."],
    buttons: [{ label: "Sign in again", action: "reload" }],
    status: "Not connected",
  },
  "host-key": {
    title: "This may not be your shell box",
    paragraphs: [
      "It identified itself with an unexpected key, so you were not asked for your password.",
      "Did you remove its login volume and run `setup-login` again? Then update `SHELLHATCH_SSH_HOST_KEY`. If not, do not continue.",
    ],
    buttons: [retry, close],
    status: "Not connected",
  },
  unreachable: {
    title: "The shell box does not answer",
    paragraphs: [
      "Check on your server that the `shellhatch-shellbox` container is running. It stops by itself when `setup-login` was never run.",
    ],
    buttons: [close, retry],
    status: "Not connected",
  },
  "too-many-tries": {
    title: "Too many wrong passwords",
    paragraphs: [
      "This terminal was closed. You can try again. If you forgot the password, set a new one with `setup-login` on your server.",
    ],
    buttons: [close, retry],
    status: "Not connected",
  },
  "too-slow": {
    title: "The login took too long",
    paragraphs: ["Logging in to the shell box has to be done within two minutes."],
    buttons: [close, retry],
    status: "Not connected",
  },
  "too-many": {
    title: "Too many terminals open",
    paragraphs: ["Close another terminal first, then try again."],
    buttons: [close, retry],
    status: "Not connected",
  },
  unknown: {
    title: "This terminal has ended",
    paragraphs: [
      "It was closed because no browser was connected for too long, or because ShellHatch restarted.",
    ],
    buttons: [close, newTerminal],
    status: "Not connected",
  },
};

/** Shown when the page cannot even begin. */
export const startPanel: Panel = {
  title: "ShellHatch does not answer",
  paragraphs: [
    "Check your internet connection, and that the `shellhatch` container is running on your server.",
  ],
  buttons: [{ label: "Reload", action: "reload" }],
  status: "Not connected",
};

export const brokenPanel: Panel = {
  title: "The connection failed",
  paragraphs: ["ShellHatch ended the connection unexpectedly. Reload this page if it keeps happening."],
  buttons: [close, retry],
  status: "Not connected",
};
