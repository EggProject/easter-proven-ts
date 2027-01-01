function* endless(): Generator<number> {
  while (true) {
    yield 1;
  }
}
function* f(list: Iterable<number>): Generator<number> {
  for (const value of list) {
    yield value;
  }
}
function probe(): number {
  const first: number[] = [1, 2];
  Object.assign(first, { [Symbol.iterator]: endless });
  let sum = 0;
  for (const step of f(first)) {
    sum += step;
  }
  return sum;
}
probe();

export {};
