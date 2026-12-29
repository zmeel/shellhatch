import { get, ServerError } from "../shared/api.ts";
import { requireElement } from "../shared/page.ts";
import { usePasskey } from "../shared/passkey.ts";
import { keepTicket } from "../shared/ticket.ts";
import { runAction } from "./action.ts";

const button = requireElement("sign-in", HTMLButtonElement);

async function signIn(): Promise<void> {
  keepTicket(await usePasskey("login"));
  location.assign("/");
}

function offerSetup(error: unknown): void {
  const isNew = error instanceof ServerError && error.code === "no_passkey";
  requireElement("setup-link", HTMLElement).hidden = !isNew;
}

/** After the detour through Cloudflare, someone may still be signed in. */
async function continueSession(): Promise<void> {
  try {
    await get("/api/session");
    location.replace("/");
  } catch {
    return; // Not signed in, which is what this page is for.
  }
}

button.addEventListener("click", () => {
  void runAction(button, signIn, offerSetup);
});
void continueSession();
