export function toJsonAny(items: any[]): number {
  let n = 0;
  for (const item of items) {
    void JSON.stringify(item).length;
  }
  return n;
}
export const probe = (): number => {
  const items: any[] = [];
  items.push({
    toJSON: (): number => {
      items.push(items[0]);
      return 1;
    },
  });
  return toJsonAny(items);
};
