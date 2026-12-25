import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function store(_price: PositiveOrZeroNumber): void {}
export function values(): Parameters<typeof store> {
  return [-1];
}
