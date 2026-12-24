import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sealed(): PositiveOrZeroNumber {
  return Object.seal({ price: 1 }).price + Object.preventExtensions({ price: 1 }).price;
}
