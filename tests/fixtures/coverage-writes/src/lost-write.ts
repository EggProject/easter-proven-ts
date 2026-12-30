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
export function writtenOver(item: Item): void {
  let first: number = -1;
  let second: number = -1;
  let third: number = -1;
  class Local extends baseOf((first = 1)) {
    static readonly second = (second = 1);
    static {
      third = 1;
    }
  }
  item.price = first + second + third;
}
