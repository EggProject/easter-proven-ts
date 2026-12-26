import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: number;
}
let saved: Item[] = [];
export function zero(): void {
  for (const item of saved) {
    item.price = 0;
  }
}
function joined(item: Item, list: Item[]): Item[] {
  return list.concat(item);
}
function byText(item: Item, list: Item[]): void {
  list["push"](item);
}
function byCall(item: Item, list: Item[]): void {
  Array.prototype.push.call(list, item);
}
export function usedAfterJoined(): number {
  const own: Item = { price: 5 };
  saved = joined(own, []);
  return own.price;
}
export function usedAfterByText(): number {
  const own: Item = { price: 5 };
  byText(own, saved);
  return own.price;
}
export function usedAfterByCall(): number {
  const own: Item = { price: 5 };
  byCall(own, saved);
  return own.price;
}
