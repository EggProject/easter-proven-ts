import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
class Keeping {
  change(item: Item): void {
    item.price = 1;
  }
}
class Lowering extends Keeping {
  override change(item: { price: number }): void {
    item.price = -1;
  }
}
export function changedWrong(): PositiveOrZeroNumber {
  const keeping: Keeping = new Lowering();
  const item: Item = { price: 5 };
  keeping.change(item);
  return item.price;
}
