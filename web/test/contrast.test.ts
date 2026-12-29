import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

type Colour = [red: number, green: number, blue: number, alpha: number];
type Scheme = "light" | "dark";

const css = readFileSync(new URL("../styles/tokens.css", import.meta.url), "utf8");
const schemes: Scheme[] = ["light", "dark"];
const textContrast = 4.5;
const controlContrast = 3;

// The backgrounds that are hardest to read against, for any text colour.
const extremes: Colour[] = [
  [0, 0, 0, 1],
  [255, 255, 255, 1],
];

function token(name: string, scheme: Scheme): Colour {
  const definition = new RegExp(`--${name}: light-dark\\((.+)\\);`).exec(css)?.[1];
  assert.ok(definition, `--${name} is missing from tokens.css`);
  const parts = definition.split(/,\s*(?=#|rgb)/);
  return parseColour(parts[scheme === "light" ? 0 : 1] ?? "");
}

function parseColour(text: string): Colour {
  const isHex = /^#[0-9a-f]{6}$/i.test(text);
  const numbers = isHex
    ? [1, 3, 5].map((start) => Number.parseInt(text.slice(start, start + 2), 16))
    : (text.match(/[\d.]+/g) ?? []).map(Number);
  const [red, green, blue, alpha = 1] = numbers;
  assert.ok(red !== undefined && green !== undefined && blue !== undefined, `colour: ${text}`);
  return [red, green, blue, alpha];
}

function layer(top: Colour, bottom: Colour): Colour {
  const mix = (index: 0 | 1 | 2): number => top[index] * top[3] + bottom[index] * (1 - top[3]);
  return [mix(0), mix(1), mix(2), 1];
}

function luminance(colour: Colour): number {
  const linear = (channel: number): number => {
    const value = channel / 255;
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * linear(colour[0]) + 0.7152 * linear(colour[1]) + 0.0722 * linear(colour[2]);
}

function contrast(first: Colour, second: Colour): number {
  const [darker = 0, lighter = 0] = [luminance(first), luminance(second)].sort((a, b) => a - b);
  return (lighter + 0.05) / (darker + 0.05);
}

/** Stacks the named layers on black and on white, and returns the worst result. */
function worstContrast(front: string, layers: string[], scheme: Scheme): number {
  const results = extremes.map((backdrop) => {
    const background = layers.reduce((below, name) => layer(token(name, scheme), below), backdrop);
    return contrast(token(front, scheme), background);
  });
  return Math.min(...results);
}

function checkContrast(front: string, layers: string[], minimum: number): void {
  for (const scheme of schemes) {
    const result = worstContrast(front, layers, scheme);
    const pair = `${front} on ${layers.join(" + ")} (${scheme}): ${result.toFixed(2)}`;
    assert.ok(result >= minimum, `${pair}, needs ${String(minimum)}`);
  }
}

test("the calculation matches the WCAG reference values", () => {
  assert.equal(contrast([0, 0, 0, 1], [255, 255, 255, 1]), 21);
  assert.equal(contrast([119, 119, 119, 1], [255, 255, 255, 1]).toFixed(2), "4.48");
});

test("text on glass is readable, whatever is behind it", () => {
  for (const ink of ["ink", "ink-muted", "ink-danger"]) {
    checkContrast(ink, ["glass-fill"], textContrast);
  }
  checkContrast("ink", ["glass-fill", "glass-raised"], textContrast);
});

test("text on solid surfaces is readable", () => {
  for (const ink of ["ink", "ink-muted", "ink-danger"]) {
    checkContrast(ink, ["solid-fill"], textContrast);
    checkContrast(ink, ["solid-raised"], textContrast);
  }
  checkContrast("accent-ink", ["accent"], textContrast);
});

test("terminal colours are readable, on an opaque background", () => {
  for (const ink of ["ink", "red", "green", "yellow", "blue", "magenta", "cyan", "dim"]) {
    checkContrast(`terminal-${ink}`, ["terminal"], textContrast);
  }
  checkContrast("terminal-ink", ["terminal-selection"], textContrast);
  for (const scheme of schemes) {
    assert.equal(token("terminal", scheme)[3], 1);
  }
});

test("focus rings and control borders stand out", () => {
  checkContrast("focus", ["glass-fill"], controlContrast);
  checkContrast("focus", ["solid-fill"], controlContrast);
  checkContrast("focus", ["terminal"], controlContrast);
  checkContrast("solid-edge", ["solid-fill"], controlContrast);
  checkContrast("ink-muted", ["glass-fill"], controlContrast);
});
