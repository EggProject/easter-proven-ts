// The element is given on one path only.
export function* g(go: boolean): Generator<number, void> {
  if (go) {
    yield 1;
  }
  yield* g(go);
}
