import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function changed(item: Item, name: "price"): void {
  item[name] = -1;
}

export function changedByAConstant(item: Item): void {
  const name = "price";
  item[name] = -1;
}

export function changedByAKey(item: Item, name: keyof Item): void {
  item[name] = -1;
}

export function changedInParentheses(item: Item): void {
  item[("price")] = -1;
}

export function changedByAJoinedKey(open: { [name: string]: number; price: PositiveOrZeroNumber }): void {
  open["pri" + "ce"] = -1;
}

export function returnedWithItsCondition(item: Item): PositiveOrZeroNumber {
  const name = "price";
  item[name] = -1;
  return item.price;
}

export function changedRight(item: Item, name: keyof Item): void {
  item[name] = 2;
}
