// The call is the default of a pattern.
export function* g(go: { one?: number }): Generator<number, number> {
  const { one = yield* g(go) } = go;
  yield 1;
  return one;
}
