export type IconName = "alert" | "check" | "close" | "key";

export function icon(name: IconName): SVGSVGElement {
  const namespace = "http://www.w3.org/2000/svg";
  const picture = document.createElementNS(namespace, "svg");
  const use = document.createElementNS(namespace, "use");
  picture.classList.add("icon");
  picture.ariaHidden = "true";
  use.setAttribute("href", `#i-${name}`);
  picture.append(use);
  return picture;
}

/** Shows words between backticks as code. */
export function paragraph(text: string): HTMLParagraphElement {
  const element = document.createElement("p");
  const pieces = text.split("`").map((piece, index) => {
    if (index % 2 === 0) {
      return piece;
    }
    const code = document.createElement("code");
    code.textContent = piece;
    return code;
  });
  element.append(...pieces);
  return element;
}
