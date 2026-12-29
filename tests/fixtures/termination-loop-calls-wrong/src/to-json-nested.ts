export function toJsonNested(items: { inner: object }[]): number {
  let n = 0;
  for (const item of items) {
    void JSON.stringify([item]).length;
  }
  return n;
}
export const probe = (): number => {
  const items: { inner: object }[] = [];
  class Deep {
    toJSON(): number {
      items.push(items[0]!);
      return 1;
    }
  }
  items.push({ inner: { deep: new Deep() } });
  return toJsonNested(items);
};
