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
function probe(list: Iterable<number>): number {
  let sum = 0;
  for (const step of f(list)) {
    sum += step;
  }
  return sum;
}
probe([1, 2]);
probe(endless());

export {};
