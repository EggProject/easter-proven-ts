import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

let price: PositiveOrZeroNumber = 1;
for (let index = 0; index < 1; index += 1) {
  price = 2;
}
for (let index = 0; index < 1; index += 1) {
  price = -1;
}
export function read(): number {
  return price;
}
