import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lowered(fee: PositiveOrZeroNumber, price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(fee, price);
}
export function bound(): PositiveOrZeroNumber {
  const withFee = lowered.bind(null, 1);
  return withFee(2);
}
