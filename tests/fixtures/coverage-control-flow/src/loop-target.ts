import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  name: NonEmptyString;
  price: PositiveOrZeroNumber;
}
export function field(item: Item): void {
  for (item.price of [-1]) {}
}
export function fieldInAForIn(item: Item): void {
  for (item.name in { "": 1 }) {}
}
export function fieldInAPattern(item: Item): void {
  for ([item.price] of [[-1]]) {}
}
export function element(prices: PositiveOrZeroNumber[]): void {
  for (prices[0] of [-1]) {}
}
export function variable(): number {
  let price: PositiveOrZeroNumber = 1;
  for (price of [-1]) {}
  return price;
}
export class Till {
  last: PositiveOrZeroNumber = 1;
  close(): void {
    for (this.last of [-1]) {}
  }
}
export function keyWrong(): PositiveOrZeroNumber {
  let key = "a";
  for (key in ["a"]) {
  }
  return key === "a" ? 1 : -1;
}
export function keyOfAnArray(item: Item): void {
  for (item.name in [""]) {
  }
}
