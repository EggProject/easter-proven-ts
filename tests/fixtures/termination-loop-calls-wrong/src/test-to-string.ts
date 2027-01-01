export function testToString(items: object[]): number {
  let n = 0;
  for (const item of items) {
    void (/a/u.test(item as unknown as string) ? 1 : 2);
  }
  return n;
}
export const probe = (): number => {
  const items: object[] = [];
  items.push({
    toString: (): string => {
      items.push(items[0]!);
      return "a";
    },
  });
  return testToString(items);
};
