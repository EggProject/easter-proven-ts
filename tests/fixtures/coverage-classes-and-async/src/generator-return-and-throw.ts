import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function* prices(): Generator<number, number> {
  yield 1;
  return 2;
}
export function returned(): PositiveOrZeroNumber {
  return prices().return(3).value;
}
export function thrown(): PositiveOrZeroNumber {
  return prices().throw(new Error("stopped")).value;
}
