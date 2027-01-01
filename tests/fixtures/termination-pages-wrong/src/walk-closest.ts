export function walk(node: Element): void {
  const outer = node.closest("div");
  if (outer !== null) {
    walk(outer);
  }
}
