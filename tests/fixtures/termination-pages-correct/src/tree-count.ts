export function depth(node: Element): number {
  let largest = 0;
  for (const child of node.children) {
    largest = Math.max(largest, depth(child));
  }
  return largest + 1;
}
