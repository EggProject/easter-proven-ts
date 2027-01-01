import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Basket {
  readonly total: PositiveOrZeroNumber = 0;
  totalOf(other: this): PositiveOrZeroNumber {
    return other.total;
  }
  totalOfWrong(other: this): PositiveOrZeroNumber {
    return other.total - 1;
  }
}
export class TaxedBasket extends Basket {
  readonly tax: PositiveOrZeroNumber = 0;
}
export function mergedWrong(basket: TaxedBasket, methods: Omit<Basket, "total">): number {
  return basket.totalOf({ ...methods, total: 1, tax: -1 });
}
export function merged(basket: TaxedBasket, methods: Omit<Basket, "total">): number {
  return basket.totalOf({ ...methods, total: 1, tax: 1 });
}
export function inherited(basket: TaxedBasket): Basket {
  return basket;
}
