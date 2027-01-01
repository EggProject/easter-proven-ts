import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Store {
  keep(price: number): number {
    return price;
  }
}
class StrictStore extends Store {
  override keep(price: PositiveOrZeroNumber): number {
    return price;
  }
}
export function kept(): number {
  const store: Store = new StrictStore();
  return store.keep(-1);
}
export class WideStore extends StrictStore {
  override keep(price: number): number {
    return price;
  }
}
class Basket {
  readonly total: PositiveOrZeroNumber = 0;
  totalOf(other: this): PositiveOrZeroNumber {
    return other.total;
  }
}
export class TaxedBasket extends Basket {
  readonly tax: PositiveOrZeroNumber = 0;
  override totalOf(other: this): PositiveOrZeroNumber {
    return other.tax;
  }
}
