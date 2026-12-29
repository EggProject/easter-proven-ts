function* grow(values: number[]): Generator<number, void> {
  for (const value of values) {
    yield value;
    values.push(value + 1);
  }
}
export function run(): number {
  let last = 0;
  for (const value of grow([1])) {
    last = value;
  }
  return last;
}
