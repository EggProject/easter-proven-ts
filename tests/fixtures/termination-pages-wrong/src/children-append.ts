export function f(node: Element): void {
  for (const child of node.children) {
    console.log(child.tagName);
    node.append(document.createElement("li"));
  }
}
