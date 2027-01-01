// The reader leaves on a condition from outside.
function* from(start: number): Generator<number, void> {
  yield start;
  yield* from(start + 1);
}
export function f(stop: boolean): number {
  for (const value of from(1)) {
    if (stop) {
      return value;
    }
  }
  return 0;
}
