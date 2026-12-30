import type { PositiveNumber } from "@easter-proven-ts/types";

interface Chain {
  price: number;
  next?: this;
}

type Alias = Chain;

interface Priced extends Alias {
  price: PositiveNumber;
}

type Same<Value> = Value;

interface PricedAgain extends Same<Chain> {
  price: PositiveNumber;
}

interface Compared {
  same(other: this): number;
}

interface Compared {
  same(other: number): number;
}

interface Item extends Compared {
  price: PositiveNumber;
}

class Base {
  price: number = 1;
  next?: this;
}

class Middle extends Base {
  static next: number = 1;
}

class Strict extends Middle {
  override price: PositiveNumber = 1;
}

export function behindAlias(): Priced {
  return { price: 1, next: { price: 2 } };
}

export function overloaded(item: Item): number {
  return item.same({ price: 1, same: item.same });
}

export function besideStatic(): Strict {
  return { price: 1, next: { price: 2 } };
}

export function behindAliasWrong(): Priced {
  return { price: 1, next: { price: -1 } };
}

export function overloadedWrong(item: Item): number {
  return item.same({ price: -1, same: item.same });
}

export function besideStaticWrong(): Strict {
  return { price: 1, next: { price: -1 } };
}

export function behindParameter(): PricedAgain {
  return { price: 1, next: { price: 2 } };
}

export function behindParameterWrong(): PricedAgain {
  return { price: 1, next: { price: -1 } };
}
