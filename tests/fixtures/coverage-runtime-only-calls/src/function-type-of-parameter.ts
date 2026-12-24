import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const store: (value: number) => string = (value: PositiveOrZeroNumber): string => String(value >= 0);

function kept(price: PositiveOrZeroNumber): number {
  return price;
}

export function visited(): void {
  [-1].forEach(kept);
}

export function asserted(): number {
  return (kept as (price: number) => number)(-1);
}
