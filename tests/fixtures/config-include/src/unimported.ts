import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function unimported(paid: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return paid - 1;
}
