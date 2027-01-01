export function walk(node: Element): void {
  let child = node.firstElementChild;
  child = node;
  walk(child);
}
