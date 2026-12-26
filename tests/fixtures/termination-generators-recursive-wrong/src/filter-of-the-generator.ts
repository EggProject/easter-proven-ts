// Filter of the generator.
function* from(start: number): Generator<number, void> {
  yield start;
  yield* from(start + 1);
}
export function f(): number {
  for (const value of from(1).filter((one: number): boolean => one < 0)) {
    return value;
  }
  return 0;
}
