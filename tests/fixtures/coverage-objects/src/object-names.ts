import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function countedNames(): PositiveOrZeroNumber {
  return Object.getOwnPropertyNames({ price: 1 }).length === 1 ? 1 : -1;
}
export function countedSymbols(): PositiveOrZeroNumber {
  return Object.getOwnPropertySymbols({ [Symbol.iterator]: 1 }).length === 1 ? 1 : -1;
}
