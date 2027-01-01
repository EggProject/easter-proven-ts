export function f(node: Element): void {
  for (const child of node.querySelectorAll("li")) {
    child.setAttribute("title", "one");
  }
}
