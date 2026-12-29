export function sortCallbackName(items: number[]): number {
  const compare = (a: number, b: number): number => {
    items.push(1);
    return a - b;
  };
  let n = 0;
  for (const item of items) {
    void [item, 1].sort(compare).length;
  }
  return n;
}
export const probe = (): number => sortCallbackName([1]);
