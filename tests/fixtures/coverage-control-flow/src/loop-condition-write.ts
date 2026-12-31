import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function decremented(item: Item): void {
  let count: number = 1;
  while (count-- > 0) {}
  item.price = count;
}
export function inAFor(item: Item): void {
  let count: number = 1;
  for (; --count >= 0; ) {}
  item.price = count;
}
export function assigned(item: Item): void {
  let count: number = 1;
  while ((count = count - 1) >= 0) {}
  item.price = count;
}
export function besideAnotherTest(item: Item): void {
  let count: number = 1;
  while (count-- > 0 && item.price > 0) {}
  item.price = count;
}
export function counterpart(item: Item): void {
  let count: number = 1;
  while (count-- > 0) {}
  item.price = count === -1 ? 1 : -1;
}
