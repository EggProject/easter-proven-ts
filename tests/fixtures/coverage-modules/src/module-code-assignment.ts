import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

let price: PositiveOrZeroNumber = 1;
price = 2;
price = -1;
export function read(): number {
  return price;
}
