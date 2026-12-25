import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function same(first: number, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return first == second ? first : 0;
}
export function sameWrong(first: number, second: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return first != second ? first : 0;
}
export function equalityAsValueWrong(first: string, second: string): PositiveOrZeroNumber {
  const isSame = first == second;
  return isSame === true ? -1 : 1;
}
