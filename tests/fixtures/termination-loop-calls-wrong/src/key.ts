type Item = { toString(): string };
export function key(items: Item[], table: Record<string, number>): void {
  for (const item of items) {
    void table[item as unknown as string];
  }
}
export const probe = (): void => {
  const items: Item[] = [];
  items.push({
    toString: (): string => {
      items.push(items[0]!);
      return "a";
    },
  });
  key(items, {});
};
