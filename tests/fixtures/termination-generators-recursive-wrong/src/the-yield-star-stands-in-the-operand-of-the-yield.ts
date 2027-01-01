// The yield star stands in the operand of the yield.
export function* g(): Generator<number, number> {
  yield yield* g();
  return 1;
}
