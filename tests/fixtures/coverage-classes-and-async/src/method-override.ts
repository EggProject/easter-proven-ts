import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Base {
  price(): PositiveOrZeroNumber {
    return 1;
  }
}

export class Derived extends Base {
  override price(): PositiveOrZeroNumber {
    return 2;
  }
}

export class DerivedWrong extends Base {
  override price(): PositiveOrZeroNumber {
    return -2;
  }
}
