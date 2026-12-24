import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function* prices(): Generator<PositiveOrZeroNumber, PositiveOrZeroNumber> {
  yield 1;
  return 2;
}
export function first(): PositiveOrZeroNumber {
  return prices().next().value;
}
