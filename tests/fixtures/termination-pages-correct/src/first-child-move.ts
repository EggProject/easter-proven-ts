export function f(node: Element, target: Element): void {
  while (node.firstChild) {
    target.append(node.firstChild);
  }
}
