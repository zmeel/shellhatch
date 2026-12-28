/**
 * Makes xterm.js work without 'unsafe-inline' in the Content Security Policy.
 * It creates style elements, which then need the nonce of this response. It also
 * sets style attributes, which the policy blocks, but the same styles through
 * the CSSOM are allowed. Both only accept what our own scripts do.
 */
export function allowTerminalStyles(nonce: string): void {
  const createElement = document.createElement.bind(document);
  document.createElement = (name: string, options?: ElementCreationOptions): HTMLElement => {
    const element = createElement(name, options);
    if (element instanceof HTMLStyleElement) {
      element.nonce = nonce;
    }
    return element;
  };
  replaceStyleAttribute();
}

function replaceStyleAttribute(): void {
  const original = Object.getOwnPropertyDescriptor(Element.prototype, "setAttribute");
  const setAttribute = original?.value as (this: Element, name: string, value: string) => void;
  Element.prototype.setAttribute = function (this: Element, name: string, value: string): void {
    if (name === "style" && this instanceof HTMLElement) {
      this.style.cssText = value;
    } else {
      setAttribute.call(this, name, value);
    }
  };
}
