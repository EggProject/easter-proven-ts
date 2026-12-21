import type { NonNegative } from "@easter-proven-ts/types";

export function fromAny(value: any): NonNegative {
  const amount: number = value;
  return amount;
}
