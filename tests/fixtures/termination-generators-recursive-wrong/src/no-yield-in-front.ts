// No yield in front.
export function* from(start: number): Generator<number, void> {
  yield* from(start + 1);
}
