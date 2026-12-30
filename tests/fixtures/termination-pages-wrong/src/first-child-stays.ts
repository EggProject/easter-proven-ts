export function f(node: Element): void {
  while (node.firstChild) {
    console.log(node.firstChild.nodeName);
  }
}
