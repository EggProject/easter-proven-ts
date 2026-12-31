export function f(node: Element, other: Element): void {
  for (const name of node.classList) {
    other.classList.add(name);
  }
}
