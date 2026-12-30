export function f(node: Element): void {
  while (node.firstChild) {
    node.firstChild.replaceWith(document.createElement("p"));
  }
}
