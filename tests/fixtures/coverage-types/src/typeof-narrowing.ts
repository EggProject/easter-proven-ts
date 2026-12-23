import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function amountOf(value: PositiveOrZeroNumber | string): PositiveOrZeroNumber {
  return typeof value === "number" ? value : value.length;
}
