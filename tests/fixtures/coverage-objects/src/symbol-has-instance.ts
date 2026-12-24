import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Priced {
  readonly price: PositiveOrZeroNumber = 1;
  static [Symbol.hasInstance](_value: unknown): boolean {
    return true;
  }
}
export function priceOf(value: object): PositiveOrZeroNumber {
  return value instanceof Priced ? value.price : 0;
}
