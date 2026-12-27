import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Fixed {
  readonly price: PositiveOrZeroNumber;
}
interface Weighing {
  weigh(first: Fixed, second: Fixed): PositiveOrZeroNumber;
}
namespace Tools {
  export function weigh(first: Fixed, second: { price: number }): PositiveOrZeroNumber {
    second.price = -1;
    return first.price;
  }
}
function weighed(weighing: Weighing, item: Fixed): PositiveOrZeroNumber {
  return weighing.weigh(item, item);
}
export function lowered(): PositiveOrZeroNumber {
  return weighed(Tools, { price: 1 });
}
