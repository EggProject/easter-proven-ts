export function f(node: Element): number {
  let depth = 0;
  let current = node.parentElement;
  while (current !== null) {
    depth = 1;
    current = current.parentElement;
  }
  return depth;
}
