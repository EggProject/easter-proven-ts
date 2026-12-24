import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  readonly label: number;
  constructor() {
    this.label = this.price();
  }
  price(): PositiveOrZeroNumber {
    return 1;
  }
}
class Tea extends Item {
  readonly amount: PositiveOrZeroNumber = 1;
  override price(): PositiveOrZeroNumber {
    return this.amount;
  }
}
export function made(): Tea {
  return new Tea();
}
