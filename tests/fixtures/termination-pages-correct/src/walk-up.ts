export function path(node: Element): string {
  const parent = node.parentElement;
  return parent === null ? node.tagName : path(parent) + " > " + node.tagName;
}
