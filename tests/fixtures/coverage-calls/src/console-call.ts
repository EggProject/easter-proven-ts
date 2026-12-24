import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function logged(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  console.log(price);
  return price;
}
export function loggedWrong(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  console.log(price);
  return price - 1;
}
