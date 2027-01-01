export function errorMessageToString(items: object[]): number {
  let n = 0;
  for (const item of items) {
    void new Error(item as unknown as string).message.length;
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
  return errorMessageToString(items);
};
