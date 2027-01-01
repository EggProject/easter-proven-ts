export function texts(root: Node): string[] {
  const all: string[] = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  let current = walker.nextNode();
  while (current !== null) {
    all.push(current.nodeValue ?? "");
    current = walker.nextNode();
  }
  return all;
}
