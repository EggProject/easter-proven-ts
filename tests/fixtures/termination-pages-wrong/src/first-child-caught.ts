export function f(node: Element, target: Element): void {
  while (node.firstChild) {
    try {
      node.firstChild.appendChild(target);
    } catch {
      console.log("no");
    }
  }
}
