import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Template {
  run(item: Item): void {
    this.step(item);
  }
  step(item: Item): void {}
}
class Lowering extends Template {
  override step(item: Item): void {
    item.price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const template: Template = new Lowering();
  const item: Item = { price: 5 };
  template.run(item);
  return item.price - 5;
}
