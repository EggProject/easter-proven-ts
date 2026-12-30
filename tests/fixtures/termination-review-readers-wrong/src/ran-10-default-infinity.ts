function* range(count: number = Infinity): Generator<number> {
  for (let index = 0; index < count; index++) {
    yield index;
  }
}
function all(): number {
  let sum = 0;
  for (const value of range()) {
    sum += value;
  }
  return sum;
}
all();

export {};
