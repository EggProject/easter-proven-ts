import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sign(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.sign(value);
}
