import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const price: PositiveOrZeroNumber = 1;
function shop(): number {
  return 1;
}
shop.count = 1;
shop.price = price;
export function read(given: typeof shop.count): typeof shop.count {
  return given;
}
export function priced(): typeof shop.price {
  return 1;
}
export function pricedWrong(): typeof shop.price {
  return -1;
}
