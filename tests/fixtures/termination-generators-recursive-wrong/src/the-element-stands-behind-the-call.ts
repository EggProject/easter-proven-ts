// The element stands behind the call.
export function* g(): Generator<number, void> {
  yield* g();
  yield 1;
}
