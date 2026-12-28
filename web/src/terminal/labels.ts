const maxTitleLength = 60;
const maxLinkLength = 2000;

/** Programs choose their own title, so it can contain anything. */
export function cleanTitle(title: string): string {
  // \p{C} covers control characters and the ones that reverse the text direction.
  const visible = title.replace(/\p{C}/gu, "").replace(/\s+/gu, " ").trim();
  const letters = Array.from(visible);
  return letters.length > maxTitleLength
    ? `${letters.slice(0, maxTitleLength - 1).join("")}…`
    : visible;
}

/**
 * Returns the address as the browser understands it, or nothing when it is not
 * a normal web address. The link text can claim something else entirely.
 */
export function cleanLink(address: string): string | undefined {
  if (address.length > maxLinkLength || !URL.canParse(address)) {
    return undefined;
  }
  const parsed = new URL(address);
  const isWeb = parsed.protocol === "https:" || parsed.protocol === "http:";
  return isWeb && parsed.username === "" && parsed.password === "" ? parsed.href : undefined;
}

/** A terminal that was opened elsewhere is known only by its start time. */
export function nameFromTime(created: string): string {
  const time = new Date(created);
  if (Number.isNaN(time.getTime())) {
    return "Terminal";
  }
  const [hours, minutes] = [time.getHours(), time.getMinutes()].map((part) =>
    String(part).padStart(2, "0"),
  );
  return `Terminal from ${String(hours)}:${String(minutes)}`;
}
