function* range(count: number): Generator<number> {
  for (let index = 0; index < count; index++) {
    yield index;
  }
}
function all(limit: number): number {
  let sum = 0;
  for (const value of range(limit)) {
    sum += value;
  }
  return sum;
}
all(Infinity);

export {};
