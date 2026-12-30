function* endless(): Generator<number> {
  while (true) {
    yield 1;
  }
}
function* f(list: Iterable<number>): Generator<number> {
  list = endless();
  for (const value of list) {
    yield value;
  }
}
function probe(): number {
  const first: number[] = [1, 2];
  let sum = 0;
  for (const step of f(first)) {
    sum += step;
  }
  return sum;
}
probe();

export {};
