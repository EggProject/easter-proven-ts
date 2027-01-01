function* more(items: number[]): Generator<number> {
  items.push(1);
  yield 1;
}
export function setOfGenerator(items: number[]): number {
  let n = 0;
  for (const item of items) {
    const steps = more(items);
    void (new Set(steps).size + item);
  }
  return n;
}
export const probe = (): number => setOfGenerator([1]);
