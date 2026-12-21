import type { NonNegative } from "@easter-proven-ts/types";

class Base {
  price(): NonNegative {
    return 1;
  }
}

export class Derived extends Base {
  override price(): NonNegative {
    return 2;
  }
}

export class DerivedWrong extends Base {
  override price(): NonNegative {
    return -2;
  }
}
