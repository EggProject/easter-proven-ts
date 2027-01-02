import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function second(): PositiveOrZeroNumber {
  return [1, 2].map((price: number): number => price * 2)[1] === 4 ? 1 : -1;
}
export function firstIsKept(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && prices.map((price: number): number => price)[0] !== 5 ? -1 : 1;
}
export function secondWrong(): PositiveOrZeroNumber {
  return [1, 2].map((price: number): number => price * 2)[1] === 4 ? -1 : 1;
}
export function firstIsKeptWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && prices.map((price: number): number => price)[1] !== 5 ? -1 : 1;
}
