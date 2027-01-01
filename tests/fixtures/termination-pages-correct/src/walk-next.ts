export function walk(node: Node | null, found: string[]): void {
  if (node === null) {
    return;
  }
  found.push(node.nodeName);
  walk(node.firstChild, found);
  walk(node.nextSibling, found);
}
