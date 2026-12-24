import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function same(): PositiveOrZeroNumber {
  return Object.is(1, 1) && !Object.isFrozen({ price: 1 }) && !Object.isSealed({ price: 1 }) && Object.isExtensible({}) ? 1 : -1;
}
export function owned(): PositiveOrZeroNumber {
  const item = { price: 1 };
  return Object.hasOwn(item, "price") && item.hasOwnProperty("price") && item.propertyIsEnumerable("price") && !item.isPrototypeOf(item) ? 1 : -1;
}
