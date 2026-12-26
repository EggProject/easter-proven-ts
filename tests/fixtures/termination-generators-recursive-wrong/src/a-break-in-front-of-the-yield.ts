// A break in front of the yield.
export function* g(): Generator<number, void> {
  for (;;) {
    break;
    yield 1;
  }
  yield* g();
}
