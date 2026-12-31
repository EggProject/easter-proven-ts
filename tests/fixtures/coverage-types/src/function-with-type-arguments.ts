import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
function kept<Type>(value: Type): Type {
  return value;
}
const keptItem = kept<Item>;
const tools = { keptItem: kept<Item> };

export function called(): void {
  keptItem({ price: 1 });
}
export function calledWrong(): void {
  keptItem({ price: -1 });
}
export function inAFieldWrong(): void {
  tools.keptItem({ price: -1 });
}
export function inPlaceWrong(): void {
  (kept<Item>)({ price: -1 });
}
