// Reflect.apply and Reflect.construct with a function of the project and a written list.
class Item {
  public readonly price: number;
  public constructor(price: number) {
    this.price = price;
  }
}
class Counter {
  public count = 1;
  public add(by: number): number {
    return this.count + by;
  }
}
function kept(price: number): number {
  return price;
}
function last(...values: readonly number[]): number {
  let found = 0;
  for (const value of values) {
    found = value;
  }
  return found;
}
export function applied(): number {
  return Reflect.apply(kept, undefined, [1]);
}
export function made(): Item {
  return Reflect.construct(Item, [2]);
}
export function method(): number {
  const counter = new Counter();
  return Reflect.apply(counter.add, counter, [2]);
}
export function several(): number {
  return Reflect.apply(last, undefined, [1, 2, 4]);
}
export function arrow(): number {
  return Reflect.apply((value: number): number => value, undefined, [5]);
}
