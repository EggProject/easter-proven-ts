function parts(node: Element): string {
  let all = "";
  for (const child of node.children) {
    all += show(child);
  }
  return all;
}
export function show(node: Element): string {
  return "<" + node.tagName + ">" + parts(node);
}
