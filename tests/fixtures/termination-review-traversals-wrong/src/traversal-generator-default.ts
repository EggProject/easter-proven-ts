function* read(list: number[] = [1]): Generator<number, void> {
  for (const value of list) {
    yield value;
    list.push(value);
  }
}
export function run(): number {
  let last = 0;
  for (const value of read()) {
    last = value;
  }
  return last;
}
