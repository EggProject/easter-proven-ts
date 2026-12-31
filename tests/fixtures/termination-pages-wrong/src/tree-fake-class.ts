class Plain {
  public readonly children: unknown[] = [];
}
export function walk(node: Element): void {
  for (const child of [...node.children]) {
    walk(child);
  }
}
const own = new Plain();
own.children.push(own);
walk(own as unknown as Element);
