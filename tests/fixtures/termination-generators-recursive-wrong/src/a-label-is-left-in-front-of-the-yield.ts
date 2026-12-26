// A label is left in front of the yield.
export function* g(): Generator<number, void> {
  out: {
    break out;
    yield 1;
  }
  yield* g();
}
