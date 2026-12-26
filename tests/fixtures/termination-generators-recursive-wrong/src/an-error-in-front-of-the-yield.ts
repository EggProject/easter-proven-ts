// An error in front of the yield.
export function* g(): Generator<number, void> {
  try {
    throw new Error("no");
    yield 1;
  } catch {
    yield* g();
  }
}
