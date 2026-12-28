export function reflectApply(items: number[]): number {
  let n = 0;
  for (const item of items) {
    void Reflect.apply(items.push, items, [item]);
  }
  return n;
}
export const probe = (): number => reflectApply([1]);
