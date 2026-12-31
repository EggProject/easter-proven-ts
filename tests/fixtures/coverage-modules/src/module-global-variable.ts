import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare global {
  var lowestPrice: PositiveOrZeroNumber;
}
export function changed(): number {
  globalThis.lowestPrice = -1;
  return globalThis.lowestPrice;
}
export function counterpart(): void {
  globalThis.lowestPrice = 1;
}
