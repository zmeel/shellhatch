/** A refusal or failure, with a message that is ready to show. */
export class ServerError extends Error {
  readonly code: string;

  constructor(code: string, message: string) {
    super(message);
    this.code = code;
  }
}

export const accessExpiredCode = "access-expired";

/** Sends a request that changes something, and returns the answer. */
export async function post(path: string, body: unknown = {}): Promise<unknown> {
  const response = await send(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return response.status === 204 ? undefined : await response.json();
}

export async function get(path: string): Promise<unknown> {
  const response = await send(path, {});
  return response.status === 204 ? undefined : await response.json();
}

async function send(path: string, options: RequestInit): Promise<Response> {
  const response = await tryToSend(path, options);
  // Cloudflare answers with a redirect to its sign-in page once Access expires.
  if (response.type === "opaqueredirect") {
    throw new ServerError(
      accessExpiredCode,
      "Your sign-in at Cloudflare has expired. Reload this page to sign in there again.",
    );
  }
  if (!response.ok) {
    throw await readRefusal(response);
  }
  return response;
}

async function tryToSend(path: string, options: RequestInit): Promise<Response> {
  try {
    return await fetch(path, { ...options, redirect: "manual", cache: "no-store" });
  } catch {
    throw new ServerError(
      "offline",
      "ShellHatch cannot be reached. Check your internet connection, then try again.",
    );
  }
}

async function readRefusal(response: Response): Promise<ServerError> {
  const text = await response.text();
  const isPlainText = response.headers.get("Content-Type")?.startsWith("text/plain") ?? false;
  if (isPlainText) {
    // Refused before ShellHatch looked at the request: the Access check failed.
    return new ServerError(response.status === 403 ? accessExpiredCode : "unavailable", text.trim());
  }
  return parseRefusal(text) ?? new ServerError("unknown", fallbackMessage(response.status));
}

export function parseRefusal(text: string): ServerError | undefined {
  try {
    const parsed: unknown = JSON.parse(text);
    const code = readText(parsed, "code");
    const message = readText(parsed, "message");
    return code !== "" && message !== "" ? new ServerError(code, message) : undefined;
  } catch {
    return undefined;
  }
}

/** Reads a text from an answer, or an empty text when it is not there. */
export function readText(answer: unknown, name: string): string {
  if (typeof answer !== "object" || answer === null) {
    return "";
  }
  const value: unknown = Object.entries(answer).find(([key]) => key === name)?.[1];
  return typeof value === "string" ? value : "";
}

function fallbackMessage(status: number): string {
  return `ShellHatch answered with error ${String(status)}. Check that it is running on your server, then reload this page.`;
}
