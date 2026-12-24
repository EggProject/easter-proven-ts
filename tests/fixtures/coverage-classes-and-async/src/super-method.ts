import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  price(): PositiveOrZeroNumber {
    return 1;
  }
}
export class Tea extends Item {
  override price(): PositiveOrZeroNumber {
    return super.price();
  }
}
export class TeaWrong extends Item {
  override price(): PositiveOrZeroNumber {
    return super.price() - 2;
  }
}
