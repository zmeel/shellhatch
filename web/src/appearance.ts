export const themes = ["system", "light", "dark"] as const;
export type Theme = (typeof themes)[number];

export interface Appearance {
  theme: Theme;
  glass: boolean;
}

export const defaultAppearance: Appearance = { theme: "system", glass: true };

export function parseAppearance(stored: string | null): Appearance {
  const values = parseRecord(stored);
  return {
    theme: themes.find((theme) => theme === values["theme"]) ?? defaultAppearance.theme,
    glass: typeof values["glass"] === "boolean" ? values["glass"] : defaultAppearance.glass,
  };
}

/** Browser storage can hold anything, so unreadable values count as empty. */
function parseRecord(stored: string | null): Record<string, unknown> {
  try {
    const parsed: unknown = JSON.parse(stored ?? "{}");
    return typeof parsed === "object" && parsed !== null ? { ...parsed } : {};
  } catch {
    return {};
  }
}

/** The stylesheet follows the system for as long as no theme attribute is set. */
export function applyAppearance(root: HTMLElement, appearance: Appearance): void {
  if (appearance.theme === "system") {
    delete root.dataset["theme"];
  } else {
    root.dataset["theme"] = appearance.theme;
  }
  root.dataset["glass"] = appearance.glass ? "on" : "off";
}

const storageKey = "shellhatch-appearance";

/** Some privacy settings block storage. The page then simply uses the default. */
export function loadAppearance(): Appearance {
  try {
    return parseAppearance(localStorage.getItem(storageKey));
  } catch {
    return defaultAppearance;
  }
}

export function saveAppearance(appearance: Appearance): void {
  try {
    localStorage.setItem(storageKey, JSON.stringify(appearance));
  } catch {
    return;
  }
}
