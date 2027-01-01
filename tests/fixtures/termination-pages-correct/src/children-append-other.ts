export function f(node: Element, target: Element): void {
  for (const child of node.children) {
    target.append(child.cloneNode(true));
  }
}
