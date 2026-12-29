type Item = { toString(): string };
export function patternKey(items: Item[], table: Record<string, number>): void {
  for (const item of items) {
    const { [item as unknown as string]: one } = table;
    void one;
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
  patternKey(items, {});
};
