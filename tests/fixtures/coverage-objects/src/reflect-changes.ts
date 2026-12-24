import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  const item: { price: number } = { price: 1 };
  Reflect.setPrototypeOf(item, null);
  Reflect.preventExtensions(item);
  return Reflect.isExtensible(item) ? 0 : 1;
}
export function changedWrong(): PositiveOrZeroNumber {
  const item: { price: number } = { price: 1 };
  Reflect.setPrototypeOf(item, null);
  Reflect.preventExtensions(item);
  return Reflect.isExtensible(item) ? 1 : -1;
}
