import { explain } from "../shared/passkey.ts";
import { requireElement } from "../shared/page.ts";

/** Runs an action once at a time and shows what went wrong. */
export async function runAction(
  button: HTMLButtonElement,
  action: () => Promise<void>,
  onError: (error: unknown) => void = () => undefined,
): Promise<void> {
  if (button.ariaBusy === "true") {
    return;
  }
  // A disabled button would lose the keyboard focus, so it only looks busy.
  button.ariaBusy = "true";
  showMessage("");
  try {
    await action();
  } catch (error) {
    showMessage(explain(error));
    onError(error);
  } finally {
    button.ariaBusy = "false";
  }
}

function showMessage(text: string): void {
  requireElement("message-text", HTMLElement).textContent = text;
  requireElement("message", HTMLElement).hidden = text === "";
}
