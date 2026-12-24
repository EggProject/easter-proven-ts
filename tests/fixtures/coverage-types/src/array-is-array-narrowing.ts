import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(value: PositiveOrZeroNumber | readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  if (typeof value === "number") {
    return value;
  }
  return value.length;
}
