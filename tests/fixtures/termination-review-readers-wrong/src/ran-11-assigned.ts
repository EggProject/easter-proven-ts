function* range(count: number): Generator<number> {
  count = count + Infinity;
  for (let index = 0; index < count; index++) {
    yield index;
  }
}
function all(): number {
  let sum = 0;
  for (const value of range(3)) {
    sum += value;
  }
  return sum;
}
all();

export {};
