import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Plain {
  applied(item: Item): void {}
}
class Clearing extends Plain {
  override applied(item: Item): void {
    item.price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const plain: Plain = Object.assign(new Clearing(), { tag: "a" });
  const item: Item = { price: 5 };
  if ("tag" in plain) {
    plain.applied(item);
  }
  return item.price - 5;
}
