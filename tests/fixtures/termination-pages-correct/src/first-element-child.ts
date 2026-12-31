export function f(node: Element): void {
  while (node.firstElementChild !== null) {
    node.firstElementChild.remove();
  }
}
