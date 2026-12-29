function* read(list: readonly number[]): Generator<number, void> {
  for (const value of list) {
    yield value * 2;
  }
}
export function run(): number[] {
  return [...read([1, 2, 3])];
}
