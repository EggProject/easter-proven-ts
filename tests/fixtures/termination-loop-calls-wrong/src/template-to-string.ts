type Item = { toString(): string };
export function templateToString(items: Item[]): number {
  let n = 0;
  for (const item of items) {
    void `${item}`.length;
  }
  return n;
}
export const probe = (): number => {
  const items: Item[] = [];
  items.push({
    toString: (): string => {
      items.push(items[0]!);
      return "a";
    },
  });
  return templateToString(items);
};
