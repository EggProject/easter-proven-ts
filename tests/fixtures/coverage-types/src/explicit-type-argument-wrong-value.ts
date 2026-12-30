import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function kept<Value extends number>(value: Value): number {
  return value * 1;
}

export function price(): number {
  return kept<PositiveOrZeroNumber>(1);
}

export function priceWrong(): number {
  return kept<PositiveOrZeroNumber>(-1);
}
