const storageKey = "shellhatch-ticket";

/** Hands the ticket to the terminal page in this tab. It works for two minutes. */
export function keepTicket(ticket: string): void {
  sessionStorage.setItem(storageKey, ticket);
}

export function takeTicket(): string {
  const ticket = sessionStorage.getItem(storageKey) ?? "";
  sessionStorage.removeItem(storageKey);
  return ticket;
}
