import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(value: PositiveOrZeroNumber | PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  if (Array.isArray(value)) {
    return value.length;
  }
  return value;
}
