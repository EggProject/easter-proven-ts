function* f(list: any): Generator<number> {
  for (const value of list) {
    list[list.length] = 1;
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
