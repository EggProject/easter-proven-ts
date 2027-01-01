// A tree of numbers.
export function* g(depth: number): Generator<number, void> {
  yield depth;
  if (depth % 2 === 0) {
    yield* g(depth + 1);
  } else {
    yield* g(depth + 2);
  }
}
