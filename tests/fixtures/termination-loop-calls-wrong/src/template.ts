type Item = { toString(): string };
export function template(items: Item[], table: Record<string, number>): void {
  for (const item of items) {
    void `${item}`;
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
  template(items, {});
};
