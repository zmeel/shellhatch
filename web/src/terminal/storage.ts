/** What a tab needs to come back to its terminal after a refresh. */
export interface KnownTerminal {
  id: string;
  key: string;
}

const terminalsKey = "shellhatch-terminals";
const textSizeKey = "shellhatch-text-size";

export const textSizes = { smallest: 10, normal: 14, largest: 24 } as const;

/** Session storage belongs to one browser tab, and ends with it. */
export function loadTerminals(): KnownTerminal[] {
  return parseTerminals(sessionStorage.getItem(terminalsKey));
}

export function saveTerminals(terminals: KnownTerminal[]): void {
  sessionStorage.setItem(terminalsKey, JSON.stringify(terminals));
}

export function parseTerminals(stored: string | null): KnownTerminal[] {
  try {
    const parsed: unknown = JSON.parse(stored ?? "[]");
    return Array.isArray(parsed) ? parsed.filter(isKnownTerminal) : [];
  } catch {
    return [];
  }
}

function isKnownTerminal(value: unknown): value is KnownTerminal {
  return (
    typeof value === "object" &&
    value !== null &&
    "id" in value &&
    typeof value.id === "string" &&
    "key" in value &&
    typeof value.key === "string"
  );
}

export function limitTextSize(size: number): number {
  if (!Number.isFinite(size) || size === 0) {
    return textSizes.normal;
  }
  return Math.min(textSizes.largest, Math.max(textSizes.smallest, Math.round(size)));
}

export function loadTextSize(): number {
  try {
    return limitTextSize(Number(localStorage.getItem(textSizeKey)));
  } catch {
    return textSizes.normal;
  }
}

export function saveTextSize(size: number): void {
  try {
    localStorage.setItem(textSizeKey, String(size));
  } catch {
    return; // Blocked storage only means that the size is not remembered.
  }
}
