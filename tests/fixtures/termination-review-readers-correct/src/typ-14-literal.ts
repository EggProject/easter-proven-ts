function* f(list: Iterable<number>): Generator<number> {
  for (const value of list) {
    yield value * 2;
  }
}
function probe(): number {
  let sum = 0;
  for (const step of f([1, 2, 3])) {
    sum += step;
  }
  return sum;
}
console.log(probe(), [...f(new Set([1]))].length);

export {};
