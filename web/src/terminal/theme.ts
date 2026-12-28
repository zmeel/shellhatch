import type { ITheme } from "@xterm/xterm";

/**
 * xterm.js wants colours, not CSS variables. The browser works them out, so that
 * tokens.css stays the only place where colours are defined.
 */
export function readTheme(): ITheme {
  const probe = document.createElement("span");
  probe.hidden = true;
  document.body.append(probe);
  const colour = (name: string): string => {
    probe.style.color = `var(--${name})`;
    return getComputedStyle(probe).color;
  };
  const theme = { ...baseColours(colour), ...signalColours(colour) };
  probe.remove();
  return theme;
}

type Lookup = (name: string) => string;

function baseColours(colour: Lookup): ITheme {
  const [ink, background, dim] = [colour("terminal-ink"), colour("terminal"), colour("terminal-dim")];
  return {
    foreground: ink,
    background,
    cursor: ink,
    cursorAccent: background,
    selectionBackground: colour("terminal-selection"),
    selectionForeground: ink,
    black: background,
    brightBlack: dim,
    white: ink,
    brightWhite: ink,
  };
}

function signalColours(colour: Lookup): ITheme {
  const [red, green, yellow] = [
    colour("terminal-red"),
    colour("terminal-green"),
    colour("terminal-yellow"),
  ];
  const [blue, magenta, cyan] = [
    colour("terminal-blue"),
    colour("terminal-magenta"),
    colour("terminal-cyan"),
  ];
  return {
    ...{ red, green, yellow, blue, magenta, cyan },
    ...{ brightRed: red, brightGreen: green, brightYellow: yellow },
    ...{ brightBlue: blue, brightMagenta: magenta, brightCyan: cyan },
  };
}
