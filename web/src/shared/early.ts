import { applyAppearance, loadAppearance } from "../appearance.ts";

applyAppearance(document.documentElement, loadAppearance());

// Other browsers accept this filter in CSS but then draw no glass at all.
if ("userAgentData" in navigator) {
  document.documentElement.dataset["refraction"] = "on";
}
