import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function parsed(text: string): PositiveOrZeroNumber {
  return JSON.parse(text) as number;
}

export function parsedGuarded(text: string): PositiveOrZeroNumber {
  const value = JSON.parse(text) as number;
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("not a non-negative number");
  }
  return value;
}
