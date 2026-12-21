import type { NonNegative } from "@easter-proven-ts/types";

let total: NonNegative = 0;

export function subtract(amount: NonNegative): void {
  total = total - amount - 1;
}

export function current(): number {
  return total;
}
