// A reader keeps the iterator in a variable.
function* from(start: number): Generator<number, void> {
  yield start;
  yield* from(start + 1);
}
export function f(): number {
  const all = from(1);
  let last = 0;
  for (const value of all) {
    last = value;
  }
  return last;
}
