export function f(node: Element): void {
  while (node.hasChildNodes()) {
    node.lastChild?.remove();
  }
}
