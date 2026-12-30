export function link(node: Node): void {
  if (node.nodeType === Node.TEXT_NODE) {
    const mark = document.createElement("mark");
    mark.textContent = node.textContent;
    node.parentNode?.replaceChild(mark, node);
    return;
  }
  for (const child of [...node.childNodes]) {
    link(child);
  }
}
