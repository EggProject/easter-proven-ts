function* range(start: number, end: number, step: number): Generator<number> {
  for (let index = start; index < end; index += step) {
    yield index;
  }
}
function all(): number {
  let sum = 0;
  for (const value of range(0, 10, 0)) {
    sum += value;
  }
  return sum;
}
all();

export {};
