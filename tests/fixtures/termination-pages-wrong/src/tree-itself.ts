export function walk(node: Element): void {
  for (const child of node.children) {
    console.log(child.tagName);
    walk(node);
  }
}
