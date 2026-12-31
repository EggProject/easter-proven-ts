export function walk(node: Element): void {
  for (const child of node.children) {
    if (child.parentElement !== null) {
      walk(child.parentElement);
    }
  }
}
