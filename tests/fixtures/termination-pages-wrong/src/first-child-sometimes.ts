export function f(node: Element): void {
  while (node.firstChild) {
    if (node.childNodes.length > 3) {
      node.firstChild.remove();
    }
  }
}
