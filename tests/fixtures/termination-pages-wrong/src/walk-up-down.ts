export function walk(node: Element): void {
  if (node.parentElement !== null) {
    walk(node.parentElement);
  }
  for (const child of node.children) {
    walk(child);
  }
}
