interface Numbers extends Set<number> {}
function* f(list: Numbers): Generator<number> {
  for (const value of list) {
    yield value;
  }
}
function probe(): number {
  const first: Numbers = new Set([1, 2]);
  for (const step of f(first)) {
    first.add(step + 2);
  }
  return first.size;
}
probe();

export {};
