export function f(node: Element): void {
  for (const child of Array.from(node.children)) {
    child.remove();
  }
}
