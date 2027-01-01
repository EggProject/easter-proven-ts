// ToArray reads it to the end.
function* from(start: number): Generator<number, void> {
  yield start;
  yield* from(start + 1);
}
export function f(): number[] {
  return from(1).toArray();
}
