function* f(list: any, other: unknown): Generator<number> {
  const held = other as { push(value: number): void };
  for (const value of list) {
    held.push(value);
    yield value;
  }
}
function probe(): number {
  const first: number[] = [1, 2];
  let sum = 0;
  for (const step of f(first, first)) {
    sum += step;
  }
  return sum;
}
probe();

export {};
