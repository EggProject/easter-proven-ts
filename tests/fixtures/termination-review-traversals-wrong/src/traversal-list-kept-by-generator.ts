let kept: number[] = [];
function* read(list: number[]): Generator<number, void> {
  kept = list;
  for (const value of list) {
    yield value;
  }
}
export function run(): number {
  let last = 0;
  for (const value of read([1])) {
    kept.push(value);
    last = value;
  }
  return last;
}
