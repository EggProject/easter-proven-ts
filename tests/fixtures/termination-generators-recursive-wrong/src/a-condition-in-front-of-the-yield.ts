// A condition in front of the yield.
export function* g(go: boolean): Generator<number, void> {
  go && (yield 1);
  yield* g(go);
}
