// Two generators that pass on to each other.
function* even(start: number): Generator<number, void> {
  yield start;
  yield* odd(start + 1);
}
function* odd(start: number): Generator<number, void> {
  yield start;
  yield* even(start + 1);
}
export function f(): number {
  for (const value of even(1)) {
    return value;
  }
  return 0;
}
