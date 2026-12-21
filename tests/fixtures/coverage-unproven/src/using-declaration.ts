import type { NonNegative } from "@easter-proven-ts/types";

class Lease implements Disposable {
  constructor(readonly price: NonNegative) {}

  [Symbol.dispose](): void {
    // released
  }
}

export function leasedPrice(price: NonNegative): NonNegative {
  using lease = new Lease(price);
  return lease.price;
}

export function leasedPriceWrong(price: NonNegative): NonNegative {
  using lease = new Lease(price);
  return lease.price - 1;
}
