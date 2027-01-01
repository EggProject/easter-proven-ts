export function walk(node: Element): void {
  for (const child of node.children) {
    walk(child.parentElement ?? child);
  }
}
