import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function remaining(
  total: PositiveOrZeroNumber,
  paid: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return paid >= total ? 0 : total - paid;
}
