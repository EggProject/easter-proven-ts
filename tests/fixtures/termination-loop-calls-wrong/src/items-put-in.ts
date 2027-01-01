interface Item {
  readonly name: string;
}
export function itemsPutIn(items: Item[]): number {
  const groups = new Map<string, Item[]>();
  for (const item of items) {
    const list = groups.get("a") ?? [];
    list.push(item);
    groups.set("a", items);
  }
  return groups.size;
}
export const probe = (): unknown => itemsPutIn([{ name: "a" }]);
