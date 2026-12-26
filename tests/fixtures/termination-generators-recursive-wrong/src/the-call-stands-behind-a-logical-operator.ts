// The call stands behind a logical operator.
export function* g(go: boolean): Generator<number, void> {
  go && (yield* g(go));
  yield 1;
}
