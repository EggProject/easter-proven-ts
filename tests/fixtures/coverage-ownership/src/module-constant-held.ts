import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
const shared: Item = { price: 5 };

class Holder {
  item: { price: number } = shared;
}
export function readWrong(): PositiveOrZeroNumber {
  new Holder().item.price = -1;
  return shared.price;
}
