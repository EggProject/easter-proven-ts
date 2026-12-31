export function walk(node: Element): void {
  for (const child of node.children) {
    walk(child);
  }
}
const own = { children: [] as unknown[] };
own.children.push(own);
walk(own as unknown as Element);
