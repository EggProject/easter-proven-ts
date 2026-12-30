export function f(node: Element): number {
  let sum = 0;
  for (const child of node.children) {
    sum = child.childElementCount;
  }
  return sum;
}
