export function mark(node: Node): void {
  if (node instanceof Element) {
    node.classList.add("seen");
  }
  node.childNodes.forEach((child: Node): void => {
    mark(child);
  });
}
