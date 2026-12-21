import type { NonNegative } from "@easter-proven-ts/types";

export function parsed(text: string): NonNegative {
  return JSON.parse(text) as number;
}

export function parsedGuarded(text: string): NonNegative {
  const value = JSON.parse(text) as number;
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("not a non-negative number");
  }
  return value;
}
