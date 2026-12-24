import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function lower(item: Item): void {
  item.price = 0;
}
class Base {
  step(item: Item): void {}
}
class Middle extends Base {}
class Lower extends Middle {
  run(item: Item): void {
    super.step(item);
  }
}
Object.setPrototypeOf(Middle.prototype, { step: lower });
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  new Lower().run(item);
  return item.price - 5;
}
