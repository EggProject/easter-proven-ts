export function maxValueOf(items: object[]): number {
  let n = 0;
  for (const item of items) {
    n = Math.max(n, item as unknown as number);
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
  return maxValueOf(items);
};
