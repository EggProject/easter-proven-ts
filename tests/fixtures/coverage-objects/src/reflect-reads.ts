import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function read(item: Item): PositiveOrZeroNumber {
  const value: unknown = Reflect.get(item, "price");
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : 0;
}
export function tested(): PositiveOrZeroNumber {
  const item = { price: 1 };
  return Reflect.has(item, "price") && Reflect.isExtensible(item) && Reflect.ownKeys(item).includes("price") && Reflect.getOwnPropertyDescriptor(item, "price") !== undefined && Reflect.getPrototypeOf(item) === Object.prototype ? 1 : -1;
}
