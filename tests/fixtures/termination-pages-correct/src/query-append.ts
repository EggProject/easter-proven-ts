export function f(node: Element): void {
  for (const child of node.querySelectorAll("li")) {
    node.append(child.cloneNode(true));
  }
}
