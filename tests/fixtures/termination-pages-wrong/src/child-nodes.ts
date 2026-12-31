export function f(node: Element): void {
  for (const child of node.childNodes) {
    node.append(child.nodeName);
  }
}
