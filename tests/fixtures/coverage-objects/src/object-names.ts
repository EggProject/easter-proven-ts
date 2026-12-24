import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(item: object): PositiveOrZeroNumber {
  return Object.getOwnPropertyNames(item).length + Object.getOwnPropertySymbols(item).length;
}
export function countedWrong(item: object): PositiveOrZeroNumber {
  return Object.getOwnPropertyNames(item).length - 1;
}
