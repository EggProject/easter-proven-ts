import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Prices {
  static halved(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return price / 2;
  }
}
export function called(): PositiveOrZeroNumber {
  return Prices.halved(2);
}
export function calledWrong(): PositiveOrZeroNumber {
  return Prices.halved(-2);
}
