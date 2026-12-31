import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export interface Item {
  price: PositiveOrZeroNumber;
}
export function write(item: Item): void {
  var price: number = -1;
  try {
    throw new Error("x");
  } catch (price: any) {
    var price: number = 5;
  }
  item.price = price;
}
export function counterpart(item: Item): void {
  var price: number = 1;
  try {
    throw new Error("x");
  } catch (price: any) {
    var price: number = -5;
  }
  item.price = price;
}
