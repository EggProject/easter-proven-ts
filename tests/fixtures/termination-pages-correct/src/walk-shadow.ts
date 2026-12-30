export function count(node: Element): number {
  let sum = 1;
  for (const child of node.children) {
    sum += count(child);
  }
  const root = node.shadowRoot;
  if (root !== null) {
    for (const child of root.children) {
      sum += count(child);
    }
  }
  return sum;
}
