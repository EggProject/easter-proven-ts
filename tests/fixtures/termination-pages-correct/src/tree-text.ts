export function text(node: Node): string {
  let all = node.nodeType === 3 ? (node.textContent ?? "") : "";
  for (const child of node.childNodes) {
    all += text(child);
  }
  return all;
}
