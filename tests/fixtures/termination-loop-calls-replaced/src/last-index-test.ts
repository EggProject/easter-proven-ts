export function lastIndexTest(items: RegExp[]): number {
  let count = 0;
  for (const item of items) {
    void item.test("a");
    count = 1;
  }
  return count;
}
export const probe = (): number => {
  const items: RegExp[] = [];
  const found = /a/u;
  items.push(found);
  found.lastIndex = {
    toString: (): string => {
      items.push(found);
      return "1";
    },
    valueOf: (): number => {
      items.push(found);
      return 0;
    },
  } as unknown as number;
  return lastIndexTest(items);
};
