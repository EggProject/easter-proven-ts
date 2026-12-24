import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

const key = "price";

export function constantKey(item: Item): number {
  item[key] = -1;
  return item.price;
}

export function parameterKey(item: Item, name: keyof Item): number {
  item[name] = -1;
  return item.price;
}

export function textInParentheses(item: Item): number {
  item[("price")] = -1;
  return item.price;
}

export function returnedWithItsCondition(item: Item): PositiveOrZeroNumber {
  item[key] = -1;
  return item.price;
}
