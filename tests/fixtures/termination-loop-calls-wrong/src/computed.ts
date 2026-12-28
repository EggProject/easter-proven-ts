type Item = { toString(): string };
export function computed(items: Item[], table: Record<string, number>): void {
  for (const item of items) {
    void { [item as unknown as string]: 1 };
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
  computed(items, {});
};
