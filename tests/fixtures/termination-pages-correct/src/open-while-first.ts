export function f(node: Element): void {
  while (node.firstChild !== null) {
    node.removeChild(node.firstChild);
  }
}
