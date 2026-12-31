export function mark(node: Element): void {
  node.classList.add("seen");
  for (const child of node.children) {
    mark(child);
  }
}
