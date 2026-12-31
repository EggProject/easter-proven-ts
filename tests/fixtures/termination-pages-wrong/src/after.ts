export function f(node: Element): void {
  for (const child of node.children) {
    child.after(document.createElement("hr"));
  }
}
