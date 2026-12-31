export function f(node: Element): void {
  for (let index = 0; index < node.children.length; index += 1) {
    node.append(document.createElement("li"));
  }
}
