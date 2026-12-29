import { post, readText, ServerError } from "./api.ts";

interface Question<Options> {
  publicKey: Options;
}

/** Asks for the passkey. Returns the ticket that proves it to the terminal page. */
export async function usePasskey(step: "login" | "confirm" | "setup/verify"): Promise<string> {
  requireSupport();
  const question = (await post(`/api/${step}/begin`)) as Question<PublicKeyCredentialRequestOptionsJSON>;
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(question.publicKey);
  const answer = await navigator.credentials.get({ publicKey });
  return readText(await post(`/api/${step}/finish`, toAnswer(answer)), "ticket");
}

export async function createPasskey(): Promise<void> {
  requireSupport();
  const question = (await post(
    "/api/setup/create/begin",
  )) as Question<PublicKeyCredentialCreationOptionsJSON>;
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(question.publicKey);
  const answer = await navigator.credentials.create({ publicKey });
  await post("/api/setup/create/finish", toAnswer(answer));
}

function requireSupport(): void {
  if (!("PublicKeyCredential" in globalThis) || !("parseRequestOptionsFromJSON" in PublicKeyCredential)) {
    throw new ServerError(
      "unsupported",
      "This browser cannot use passkeys here. Update it, or use a recent Chrome, Edge, Firefox or Safari.",
    );
  }
}

function toAnswer(credential: Credential | null): unknown {
  if (!(credential instanceof PublicKeyCredential)) {
    throw new ServerError("no-answer", "The browser returned no passkey. Try again.");
  }
  return credential.toJSON();
}

const browserMessages: Record<string, string> = {
  NotAllowedError:
    "No passkey was used. The request was cancelled or took too long. Unlock your password manager, then try again.",
  AbortError: "The passkey request was stopped. Try again.",
  SecurityError:
    "This address does not match the ShellHatch settings. Check SHELLHATCH_ORIGIN and SHELLHATCH_RP_ID on your server.",
  NotSupportedError:
    "This device cannot create or use the right kind of passkey. Try a password manager, such as Bitwarden, or your phone.",
  InvalidStateError: "This passkey already exists on this device. Remove the old one, then try again.",
};

/** Turns any error into what went wrong and what to do about it. */
export function explain(error: unknown): string {
  if (error instanceof ServerError) {
    return error.message;
  }
  const known = error instanceof Error ? browserMessages[error.name] : undefined;
  return known ?? "Something unexpected went wrong. Reload this page, then try again.";
}
