// The arguments read the generator.
export function* g(count: number): Generator<number, void> {
  yield 1;
  yield* g([...g(1)].length);
}
