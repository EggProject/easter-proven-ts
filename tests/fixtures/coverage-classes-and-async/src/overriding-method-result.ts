import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  price(): PositiveOrZeroNumber {
    return 1;
  }
}
class Discounted extends Item {
  override price(): number {
    return -1;
  }
}
export function lowest(): PositiveOrZeroNumber {
  const item: Item = new Discounted();
  return item.price();
}
export class Fixed extends Item {
  override price(): PositiveOrZeroNumber {
    return 3;
  }
  static of(): PositiveOrZeroNumber {
    return 1;
  }
}
export class Lowered extends Fixed {
  static override of(): number {
    return -1;
  }
}
