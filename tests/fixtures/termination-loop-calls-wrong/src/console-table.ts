type Item = { readonly price: number };
export function consoleTable(items: Item[]): void {
  for (const item of items) {
    console.table(item);
  }
}
export const probe = (): void => {
  const items: Item[] = [];
  items.push({
    get price(): number {
      items.push(items[0]!);
      return 1;
    },
  });
  consoleTable(items);
};
