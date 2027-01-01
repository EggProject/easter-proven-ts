// An empty generator in front.
function* nothing(): Generator<number, void> {}
export function* g(): Generator<number, void> {
  yield* nothing();
  yield* g();
}
