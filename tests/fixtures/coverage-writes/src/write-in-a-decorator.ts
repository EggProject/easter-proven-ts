import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
function noted(_price: number): (target: unknown, context: ClassDecoratorContext) => void {
  return (): void => {};
}
export function wrong(item: Item): void {
  let last: number = 1;
  @noted((last = -1))
  class Local {}
  void Local;
  item.price = last;
}
