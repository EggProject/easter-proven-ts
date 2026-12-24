import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export function byAssign(): number {
  const item: Item = { price: 1 };
  Object.assign(item, { price: -1 });
  return item.price;
}
export function bySet(): number {
  const item: Item = { price: 1 };
  Reflect.set(item, "price", -1);
  return item.price;
}
export function byDefineProperty(): number {
  const item: Item = { price: 1 };
  Object.defineProperty(item, "price", { value: -1 });
  return item.price;
}
export function byDefineProperties(): number {
  const item: Item = { price: 1 };
  Object.defineProperties(item, { price: { value: -1 } });
  return item.price;
}
export function byAPrototype(): number {
  const offer: { readonly discount?: PositiveOrZeroNumber } = {};
  Object.setPrototypeOf(offer, { discount: -1 });
  return offer.discount === undefined ? 0 : offer.discount;
}
export function byReflectDefineProperty(): number {
  const item: Item = { price: 1 };
  Reflect.defineProperty(item, "price", { value: -1 });
  return item.price;
}
export class Basket {
  readonly item: Item = { price: 1 };
  lower(): void {
    Object.assign(this.item, { price: -1 });
  }
}
