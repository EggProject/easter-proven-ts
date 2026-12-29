interface Numbers extends Set<number> {}
function* f(list: Numbers, target: Numbers): Generator<number> {
  for (const value of list) {
    target.add(target.size + 1);
    yield value;
  }
}
function probe(): number {
  const first: Numbers = new Set([1, 2]);
  const second: Numbers = new Set<number>();
  for (const step of f(first, second)) {
    if (step < 0) {
      break;
    }
  }
  return second.size;
}
console.log(probe());

export {};
