export function walk(node: Node | null, found: string[]): void {
  if (!node) {
    return;
  }
  found.push(node.nodeName);
  walk(node.lastChild, found);
  walk(node.previousSibling, found);
}
