import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

let total: PositiveOrZeroNumber = 0;

export function subtract(amount: PositiveOrZeroNumber): void {
  total = total - amount - 1;
}

export function current(): number {
  return total;
}
