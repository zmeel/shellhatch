import { applyAppearance, defaultAppearance, themes } from "../src/appearance.ts";
import type { Appearance } from "../src/appearance.ts";

const root = document.documentElement;
const screenPicker = requireElement("screen", HTMLSelectElement);
const themePicker = requireElement("theme", HTMLSelectElement);
const glassSwitch = requireElement("glass", HTMLInputElement);
const sizeLabel = requireElement("size", HTMLOutputElement);
const terminalStates = "terminal ssh-login confirm host-key settings menu notification".split(" ");

let appearance: Appearance = defaultAppearance;
let textSize = 14;

function requireElement<Type extends HTMLElement>(id: string, type: new () => Type): Type {
  const element = document.getElementById(id);
  if (!(element instanceof type)) {
    throw new Error(`The mockup has no usable element "${id}".`);
  }
  return element;
}

function showScreen(name: string): void {
  screenPicker.value = name;
  for (const part of document.querySelectorAll<HTMLElement>("[data-screens]")) {
    part.hidden = !part.dataset["screens"]?.split(" ").includes(name);
  }
  const isTerminal = terminalStates.includes(name);
  requireElement("backdrop", HTMLElement).classList.toggle("backdrop-quiet", isTerminal);
  requireElement("active-tab", HTMLElement).textContent = tabTitle(name);
}

/** Before the login or passkey check, the page knows nothing about a terminal. */
function tabTitle(screen: string): string {
  if (screen === "ssh-login" || screen === "host-key") {
    return "New terminal";
  }
  return screen === "confirm" ? "Terminal from 08:02" : "admin@nas: ~";
}

function changeAppearance(change: Partial<Appearance>): void {
  appearance = { ...appearance, ...change };
  applyAppearance(root, appearance);
  themePicker.value = appearance.theme;
  glassSwitch.checked = appearance.glass;
  const glass = appearance.glass ? "on" : "off";
  for (const button of document.querySelectorAll<HTMLElement>("[data-theme-choice]")) {
    button.ariaPressed = String(button.dataset["themeChoice"] === appearance.theme);
  }
  for (const button of document.querySelectorAll<HTMLElement>("[data-glass-choice]")) {
    button.ariaPressed = String(button.dataset["glassChoice"] === glass);
  }
}

function changeTextSize(step: number): void {
  textSize = Math.min(24, Math.max(10, textSize + step));
  root.style.setProperty("--terminal-size", `${String(textSize)}px`);
  sizeLabel.value = String(textSize);
}

function chooseTheme(value: string | undefined): void {
  changeAppearance({ theme: themes.find((theme) => theme === value) ?? "system" });
}

/** Other browsers accept this filter in CSS but then draw no glass at all. */
function detectRefraction(): void {
  if ("userAgentData" in navigator) {
    root.dataset["refraction"] = "on";
  }
}

function onClick(id: string, action: () => void): void {
  requireElement(id, HTMLElement).addEventListener("click", action);
}

function connectControls(): void {
  screenPicker.addEventListener("change", () => {
    showScreen(screenPicker.value);
  });
  themePicker.addEventListener("change", () => {
    chooseTheme(themePicker.value);
  });
  glassSwitch.addEventListener("change", () => {
    changeAppearance({ glass: glassSwitch.checked });
  });
  for (const id of ["controls", "setup-form"]) {
    requireElement(id, HTMLFormElement).addEventListener("submit", (event) => {
      event.preventDefault();
    });
  }
}

function connectTerminal(): void {
  onClick("smaller", () => {
    changeTextSize(-1);
  });
  onClick("larger", () => {
    changeTextSize(1);
  });
  onClick("open-menu", () => {
    showScreen(screenPicker.value === "menu" ? "terminal" : "menu");
  });
  onClick("open-settings", () => {
    showScreen("settings");
  });
  onClick("close-settings", () => {
    showScreen("terminal");
  });
}

function connectSettings(): void {
  for (const button of document.querySelectorAll<HTMLElement>("[data-theme-choice]")) {
    button.addEventListener("click", () => {
      chooseTheme(button.dataset["themeChoice"]);
    });
  }
  for (const button of document.querySelectorAll<HTMLElement>("[data-glass-choice]")) {
    button.addEventListener("click", () => {
      changeAppearance({ glass: button.dataset["glassChoice"] === "on" });
    });
  }
}

detectRefraction();
connectControls();
connectTerminal();
connectSettings();
changeAppearance({});
showScreen("login");
