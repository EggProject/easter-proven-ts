export function f(node: Element): void {
  while (node.lastChild) {
    node.removeChild(node.lastChild);
  }
}
