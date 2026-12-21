import type { NonNegative } from "@easter-proven-ts/types";

class Priced {
  constructor(readonly price: NonNegative) {}
}

export class Discounted extends Priced {
  constructor(price: NonNegative) {
    super(price / 2);
  }
}

export class DiscountedWrong extends Priced {
  constructor(price: NonNegative) {
    super(price - 1);
  }
}
