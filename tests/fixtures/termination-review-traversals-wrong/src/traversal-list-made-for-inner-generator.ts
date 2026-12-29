function* inner(list: number[]): Generator<number, void> {
  for (const value of list) {
    list.push(value);
    yield value;
  }
}
function* outer(): Generator<number, void> {
  yield* inner([1]);
}
export function run(): number {
  let last = 0;
  for (const value of outer()) {
    last = value;
  }
  return last;
}
