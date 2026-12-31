export function f(node: Element): void {
  while (node.querySelectorAll("li").length > 0) {
    node.append(document.createElement("li"));
  }
}
