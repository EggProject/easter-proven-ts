export function clear(node: Element): void {
  for (const child of [...node.children]) {
    clear(child);
    if (child.tagName === "SCRIPT") {
      child.remove();
    }
  }
}
