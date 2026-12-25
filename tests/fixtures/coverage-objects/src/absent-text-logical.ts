import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function withDefault(names: readonly string[]): PositiveOrZeroNumber {
  return (names[0] || "none") === undefined ? -1 : 1;
}
export function leftOfAndWrong(names: readonly string[]): PositiveOrZeroNumber {
  return (names[0] && names[1]) === undefined ? -1 : 1;
}
export function rightOfOrWrong(names: readonly string[]): PositiveOrZeroNumber {
  return (names[0] || names[1]) === undefined ? -1 : 1;
}
export function numbersWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return (prices[0] && prices[1]) === undefined ? -1 : 1;
}
