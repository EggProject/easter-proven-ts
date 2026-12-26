import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
function need(price: PositiveOrZeroNumber): number {
  return price;
}
export function called(): object {
  return { [need(1)]: 1 };
}
export function calledWrong(): object {
  return { [need(-1)]: 1 };
}
export function written(item: Item): void {
  let last: number = -1;
  const kept = { [(last = 1)]: 1 };
  item.price = last;
}
export function writtenWrong(item: Item): void {
  let last: number = 1;
  const kept = { [(last = -1)]: 1 };
  item.price = last;
}
