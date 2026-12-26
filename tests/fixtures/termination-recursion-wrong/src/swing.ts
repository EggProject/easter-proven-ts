import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";
function swing(left: PositiveOrZeroInteger, right: PositiveOrZeroInteger, toRight: boolean): PositiveOrZeroNumber {
  if (left < 1 || right < 1 || left > 100 || right > 100) { return 0; }
  return toRight ? swing(left - 1, right + 1, false) : swing(left + 1, right - 1, true);
}
export function f(): PositiveOrZeroNumber { return swing(5, 5, true); }
