function* more(items: number[]): Generator<number> {
  items.push(1);
  yield 1;
}
export function fromIterable(items: number[]): number {
  let n = 0;
  for (const item of items) {
    void (Array.from(more(items)).length + item);
  }
  return n;
}
export const probe = (): number => fromIterable([1]);
