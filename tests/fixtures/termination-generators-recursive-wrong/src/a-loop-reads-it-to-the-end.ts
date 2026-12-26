// A loop reads it to the end.
function* from(start: number): Generator<number, void> {
  yield start;
  yield* from(start + 1);
}
export function f(): number {
  let last = 0;
  for (const value of from(1)) {
    last = value;
  }
  return last;
}
