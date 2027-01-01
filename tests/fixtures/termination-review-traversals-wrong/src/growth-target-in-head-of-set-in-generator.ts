function* read(list: number[]): Generator<number, void> {
  for (list[list.length] of list) {
    yield 1;
  }
}
export function run(): number[] {
  return [...read([1])];
}
