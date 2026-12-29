export function fromCallback(items: number[]): number {
  let n = 0;
  for (const item of items) {
    void Array.from({ length: 1 }, (): number => items.push(item)).length;
  }
  return n;
}
export const probe = (): number => fromCallback([1]);
