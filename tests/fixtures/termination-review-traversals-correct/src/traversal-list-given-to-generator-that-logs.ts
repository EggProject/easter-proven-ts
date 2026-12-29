function* read(list: readonly number[], log: (value: number) => void): Generator<number, void> {
  for (const value of list) {
    log(value);
    yield value * 2;
  }
}
export function run(): number[] {
  return [...read([1, 2, 3], console.log)];
}
