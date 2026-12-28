export function assignToList(items: number[]): number {
  let n = 0;
  for (const item of items) {
    Object.assign(items, { [items.length]: item });
  }
  return n;
}
export const probe = (): number => assignToList([1]);
