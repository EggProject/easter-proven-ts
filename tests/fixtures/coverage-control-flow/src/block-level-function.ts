import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(isFree: boolean): PositiveOrZeroNumber {
  if (isFree) {
    function lowest(): PositiveOrZeroNumber {
      return 0;
    }
    return lowest();
  }
  return 1;
}
export function priceWrong(isFree: boolean): PositiveOrZeroNumber {
  if (isFree) {
    function lowest(): PositiveOrZeroNumber {
      return 0;
    }
    return lowest() - 1;
  }
  return 1;
}
