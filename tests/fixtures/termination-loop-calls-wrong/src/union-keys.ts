export function unionKeys(items: number[]): number {
  let n = 0;
  const other = {
    size: 1,
    has: (value: number): boolean => value > 0,
    keys: (): Iterator<number> => {
      items.push(1);
      return [1].values();
    },
  };
  const one = new Set<number>([1]);
  for (const item of items) {
    void (one.union(other).size + item);
  }
  return n;
}
export const probe = (): number => unionKeys([1]);
