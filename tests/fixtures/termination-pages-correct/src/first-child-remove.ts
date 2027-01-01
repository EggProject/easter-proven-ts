export function f(node: Element): void {
  while (node.firstChild) {
    node.firstChild.remove();
  }
}
