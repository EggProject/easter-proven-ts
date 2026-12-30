function* range(count: number): Generator<number> {
  for (let index = 0; index < count; index++) {
    yield index;
  }
}
function all(): number {
  let sum = 0;
  for (const value of range(9007199254740994)) {
    sum += value;
  }
  return sum;
}
all();

export {};
