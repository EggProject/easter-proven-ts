import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
let last: { price: number } = { price: 1 };
export function lowerLast(): void {
  last.price = -1;
}
class Archive {
  public readonly size: number = 1;
  public keep(item: { readonly price: number }): number {
    last = item;
    return 1;
  }
}
class Reader {
  public readonly size: number = 1;
  public keep(item: { readonly price: number }): number {
    return item.price;
  }
}
export function hiddenWrong(item: Item): PositiveOrZeroNumber {
  const reader: Reader = new Archive();
  reader.keep(item);
  lowerLast();
  return item.price;
}
export function onlyRead(item: Item): PositiveOrZeroNumber {
  new Reader().keep(item);
  lowerLast();
  return item.price;
}
class Registered {
  public price: number = 1;
  public get entry(): number {
    last = this;
    return 1;
  }
}
export function copied(item: Item): PositiveOrZeroNumber {
  const copy = { ...item };
  return copy.price;
}
export function read(): number {
  const registered = new Registered();
  return registered.entry;
}
