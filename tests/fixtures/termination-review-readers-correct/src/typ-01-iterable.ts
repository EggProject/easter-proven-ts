function* f(list: Iterable<number>, target: number[]): Generator<number> {
  for (const value of list) {
    target.push(value);
    yield value;
  }
}
function probe(): number {
  const first: number[] = [1, 2];
  const second: number[] = [];
  for (const step of f(first, second)) {
    if (step < 0) {
      break;
    }
  }
  return second.length;
}
console.log(probe());

export {};
