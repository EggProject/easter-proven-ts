import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Price = PositiveOrZeroNumber;
type Fee = Price;
export function doubled(fee: Fee): Fee {
  return Math.min(fee, 100) * 2;
}
export function reducedWrong(fee: Fee): Fee {
  return fee - 1;
}
