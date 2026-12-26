// The call stands behind the body of a loop.
export function* g(go: number): Generator<number, number> {
  for (let index = 0; index < go; index += yield* g(go)) {}
  yield 1;
  return 1;
}
