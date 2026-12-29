function* from(start: number): Generator<number, void> {
  yield start;
  yield* from(start + 1);
}
export function first(count: number): number[] {
  return from(1).take(count).toArray();
}
