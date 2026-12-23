import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function refund(
  paid: PositiveOrZeroNumber,
  fee: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return (paid - fee) as PositiveOrZeroNumber;
}
