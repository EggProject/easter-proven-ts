export function dateValueOf(items: object[]): number {
  let n = 0;
  for (const item of items) {
    void new Date(item as unknown as number).getTime();
  }
  return n;
}
export const probe = (): number => {
  const items: object[] = [];
  items.push({
    valueOf: (): number => {
      items.push(items[0]!);
      return 1;
    },
  });
  return dateValueOf(items);
};
