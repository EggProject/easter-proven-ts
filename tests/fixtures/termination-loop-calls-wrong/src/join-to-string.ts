export function joinToString(items: object[]): number {
  let n = 0;
  for (const item of items) {
    void [item].join("").length;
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
  return joinToString(items);
};
