export function f(node: Element): void {
  while (node.children.length > 0) {
    node.children[0]?.remove();
  }
}
