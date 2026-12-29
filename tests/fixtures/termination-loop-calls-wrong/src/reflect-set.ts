export function reflectSet(items: number[]): number {
  let n = 0;
  for (const item of items) {
    Reflect.set(items, items.length, item);
  }
  return n;
}
export const probe = (): number => reflectSet([1]);
