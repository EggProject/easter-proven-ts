function* more(items: number[]): Generator<number> {
  while (true) {
    items.push(1);
    yield 1;
  }
}
export function fromStoredGenerator(items: number[]): number {
  let n = 0;
  const steps = more(items);
  for (const item of items) {
    void item;
    steps.next();
  }
  return n;
}
export const probe = (): number => fromStoredGenerator([1]);
