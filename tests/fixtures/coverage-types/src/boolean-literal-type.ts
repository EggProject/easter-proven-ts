import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function priced(isKnown: true): PositiveOrZeroNumber {
  return isKnown === true ? 1 : -1;
}
