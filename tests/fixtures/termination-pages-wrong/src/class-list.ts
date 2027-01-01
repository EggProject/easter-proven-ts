export function f(node: Element): void {
  for (const name of node.classList) {
    node.classList.add(name + "x");
  }
}
