import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Money {
  get cents(): PositiveOrZeroNumber {
    return 1;
  }
}

interface Item {
  price: PositiveOrZeroNumber;
}

function made(): Item {
  return { price: 1 };
}

export class Shop {
  item = made();
}

export function assignedAgain(isOther: boolean): Shop {
  let shop = new Shop();
  if (isOther) {
    shop = new Shop();
  }
  return shop;
}

export function last(prices: number[]): Money {
  let found: Money | null = null;
  for (const price of prices) {
    if (price > 0) {
      found = new Money();
    }
  }
  if (found === null) {
    throw new Error("no price");
  }
  return found;
}

export function either(given: Shop | undefined): Shop {
  return given ?? new Shop();
}

export function eitherWrong(given: { cents: number } | undefined): Money {
  return given ?? new Money();
}

export function named(all: Map<string, Money>, name: string): Money {
  let found = all.get(name);
  if (found === undefined) {
    found = new Money();
    all.set(name, found);
  }
  return found;
}

export function namedWrong(all: Map<string, Money>): void {
  all.set("a", { cents: -1 });
}

export function copied(given: Map<string, Money>): Map<string, Money> {
  const all = new Map<string, Money>();
  for (const [name, money] of given) {
    all.set(name, money);
  }
  return all;
}

export function distinct(list: Money[]): Set<Money> {
  return new Set(list);
}

export function pair(): [Money, Money] {
  return [new Money(), new Money()];
}

export function moneyOrName(value: Money | string): Money | string {
  return value;
}
