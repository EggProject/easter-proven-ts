import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function parsed(text: string): PositiveOrZeroNumber {
  return Number.parseInt(text, 10);
}

export function parsedGuarded(text: string): PositiveOrZeroNumber {
  const value = Number.parseInt(text, 10);
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("not a non-negative integer");
  }
  return value;
}
