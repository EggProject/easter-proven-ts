import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Prices {
  amount: number;
  price: PositiveOrZeroNumber;
}
function keyOf(place: 1): "amount";
function keyOf(place: number): "amount" | "price";
function keyOf(place: number): "amount" | "price" {
  return place > 0 ? "price" : "amount";
}
export function written(prices: Prices): void {
  prices[keyOf(1)] = 1;
}
export function writtenWrong(prices: Prices): void {
  prices[keyOf(1)] = -1;
}
