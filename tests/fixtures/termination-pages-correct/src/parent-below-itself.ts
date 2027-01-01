export function f(node: Element): void {
  for (const child of node.children) {
    child.append(node);
  }
}
