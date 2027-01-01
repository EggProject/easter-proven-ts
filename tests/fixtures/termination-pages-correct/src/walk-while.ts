export function names(node: Node, found: string[]): void {
  found.push(node.nodeName);
  let child = node.firstChild;
  while (child) {
    names(child, found);
    child = child.nextSibling;
  }
}
