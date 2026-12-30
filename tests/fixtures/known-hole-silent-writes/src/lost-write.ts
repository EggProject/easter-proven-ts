import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function inAField(item: Item): void {
  let last: number = 1;
  class Local {
    readonly price = (last = -1);
  }
  const local = new Local();
  item.price = last;
}
export function inAStaticField(item: Item): void {
  let last: number = 1;
  class Local {
    static readonly price = (last = -1);
  }
  item.price = last;
}
function baseOf(price: number): new () => object {
  return class {
    readonly price = price;
  };
}
export function inExtends(item: Item): void {
  let last: number = 1;
  class Local extends baseOf((last = -1)) {}
  item.price = last;
}
export function inACallee(item: Item): void {
  let last: number = 1;
  const readerOf =
    (price: number): (() => number) =>
    (): number =>
      price;
  readerOf((last = -1))();
  item.price = last;
}
function noted(_price: number): (target: unknown, context: ClassDecoratorContext) => void {
  return (): void => {};
}
export function inADecorator(item: Item): void {
  let last: number = 1;
  @noted((last = -1))
  class Local {}
  void Local;
  item.price = last;
}
