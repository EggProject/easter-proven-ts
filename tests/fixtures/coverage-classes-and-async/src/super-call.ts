import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Priced {
  constructor(readonly price: PositiveOrZeroNumber) {}
}

export class Discounted extends Priced {
  constructor(price: PositiveOrZeroNumber) {
    super(price / 2);
  }
}

export class DiscountedWrong extends Priced {
  constructor(price: PositiveOrZeroNumber) {
    super(price - 1);
  }
}
