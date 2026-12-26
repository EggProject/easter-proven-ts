// The iterable is chosen.
export function* g(go: boolean): Generator<number, void> {
  yield* go ? g(go) : [1];
  yield 1;
}
