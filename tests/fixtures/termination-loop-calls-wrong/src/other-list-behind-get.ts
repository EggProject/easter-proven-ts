interface Item {
  readonly name: string;
}
export function otherListBehindGet(items: Item[]): number {
  const groups = new Map<string, Item[]>();
  for (const item of items) {
    const list = groups.get(item.name) ?? items;
    list.push({ name: item.name + "a" });
  }
  return groups.size;
}
export const probe = (): unknown => otherListBehindGet([{ name: "a" }]);
