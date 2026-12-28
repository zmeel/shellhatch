/** Finds an element that has to be there. A missing one is a mistake in the page. */
export function requireElement<Type extends Element>(id: string, type: new () => Type): Type {
  const element = document.getElementById(id);
  if (!(element instanceof type)) {
    throw new Error(`The page has no usable element "${id}".`);
  }
  return element;
}
