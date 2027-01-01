export function stringToPrimitive(items: object[]): number {
  let n = 0;
  for (const item of items) {
    void String(item).length;
  }
  return n;
}
export const probe = (): number => {
  const items: object[] = [];
  items.push({
    [Symbol.toPrimitive]: (): string => {
      items.push(items[0]!);
      return "a";
    },
  });
  return stringToPrimitive(items);
};
