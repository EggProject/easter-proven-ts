function* read(list: number[]): Generator<number, void> {
  for ([list[list.length]] of list.map((one: number): number[] => [one])) {
    yield 1;
  }
}
export function run(): number {
  const list = [1];
  let last = 0;
  for (list[list.length] of list) {
    last += 1;
  }
  return last + [...read([1])].length;
}
