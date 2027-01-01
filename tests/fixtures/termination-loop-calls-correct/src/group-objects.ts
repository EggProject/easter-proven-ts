interface Item {
  readonly name: string;
}
export function groupObjects(items: readonly Item[]): number {
  const groups = new Map<string, Item[]>();
  for (const item of items) {
    const list = groups.get(item.name) ?? [];
    list.push(item);
    groups.set(item.name, list);
  }
  return groups.size;
}
export const probe = (): unknown => groupObjects([{ name: "a" }, { name: "a" }, { name: "b" }]);
