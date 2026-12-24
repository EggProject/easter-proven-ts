import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return arguments[0] as number;
}
