const own: any = [];
own.children = [own];
export function walk(node: Element): void {
  for (const child of [...node.children]) {
    walk(child);
  }
}
walk(own as unknown as Element);
