import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function ofANumber(amount: number): number {
  const price = amount as PositiveOrZeroNumber;
  return price;
}
export function ofParsedData(text: string): number {
  const price = JSON.parse(text) as PositiveOrZeroNumber;
  return price;
}
export function ofAnObject(): number {
  const item = { price: -1 } as Item;
  return item.price;
}
export function bySatisfies(): number {
  const price = -1 satisfies PositiveOrZeroNumber;
  return price;
}
export function writtenAfterIt(amount: PositiveOrZeroNumber): number {
  let price = amount as PositiveOrZeroNumber;
  price = -1;
  return price;
}
