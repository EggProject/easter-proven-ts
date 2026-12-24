import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function described(): PositiveOrZeroNumber {
  const item = { price: 1 };
  const descriptor = Object.getOwnPropertyDescriptor(item, "price");
  return descriptor === undefined ? 0 : (descriptor.value as number);
}
export function all(): PositiveOrZeroNumber {
  return Object.getOwnPropertyDescriptors({ price: 1 }).price.value as number;
}
