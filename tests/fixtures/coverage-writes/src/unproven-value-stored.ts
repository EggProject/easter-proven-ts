import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
interface Box {
  item: Item;
}
export function missingWrong(box: Box, items: Item[]): void {
  const [first] = items;
  box.item = first!;
}
export function assertedWrong(box: Box, items: { price: number }[]): void {
  const found = items.at(0) as Item;
  box.item = found;
}
export function withoutATypeWrong(box: Box, item: Item, other: { price: number }): void {
  const held = { item };
  held.item = other;
  const same = held;
  box.item = same.item;
}
export function found(box: Box, items: Item[]): void {
  const first = items.at(0);
  if (first !== undefined) {
    box.item = first;
  }
}
