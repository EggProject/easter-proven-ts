import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Lease implements Disposable {
  constructor(readonly price: PositiveOrZeroNumber) {}

  [Symbol.dispose](): void {
    // released
  }
}

export function leasedPrice(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  using lease = new Lease(price);
  return lease.price;
}

export function leasedPriceWrong(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  using lease = new Lease(price);
  return lease.price - 1;
}
