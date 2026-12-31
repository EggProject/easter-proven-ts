export function find(node: Element, name: string): Element | null {
  if (node.id === name) {
    return node;
  }
  for (const child of node.children) {
    const found = find(child, name);
    if (found !== null) {
      return found;
    }
  }
  return null;
}
