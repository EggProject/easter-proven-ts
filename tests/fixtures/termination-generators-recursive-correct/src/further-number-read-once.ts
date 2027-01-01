// Further number read once.
function* from(start: number): Generator<number, void> {
  yield start;
  yield* from(start + 1);
}
export function f(): number {
  for (const value of from(1)) {
    return value;
  }
  return 0;
}
