import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const count: number = 1;
const box = { count };
export function read(given: typeof box.count): typeof box.count {
  return given;
}

const price: PositiveOrZeroNumber = 1;
const item = { price };
export function priced(): typeof item.price {
  return 1;
}
export function pricedWrong(): typeof item.price {
  return -1;
}
export function whole(): typeof item {
  return { price: 1 };
}
