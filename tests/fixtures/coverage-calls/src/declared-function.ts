import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare function low(): PositiveOrZeroNumber;

export function twice(): number {
  const value: PositiveOrZeroNumber = low();
  return value;
}

export function returned(): PositiveOrZeroNumber {
  return low();
}
