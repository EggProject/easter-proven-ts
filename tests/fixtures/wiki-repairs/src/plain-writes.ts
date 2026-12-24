import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
interface NamedItem {
  readonly name: string;
  readonly price: PositiveOrZeroNumber;
}

export function countedInTheBody(): PositiveOrZeroNumber {
  let count: number = 3;
  while (count > 0) {
    count = count - 1;
  }
  return count >= 0 ? count : 0;
}

export function lastPriceIn(item: Item, prices: readonly PositiveOrZeroNumber[]): void {
  for (const price of prices) {
    item.price = price;
  }
}

export function loweredTotal(): PositiveOrZeroNumber {
  let total: PositiveOrZeroNumber = 5;
  const lowered = (value: PositiveOrZeroNumber): PositiveOrZeroNumber => (value > 1 ? value - 1 : 0);
  total = lowered(total);
  return total;
}

export function priceOrOne(offer: { readonly price?: PositiveOrZeroNumber }): PositiveOrZeroNumber {
  const price = offer.price;
  if (price === undefined) {
    return 1;
  }
  return price;
}

export function priceOfDeclared(item: Item): PositiveOrZeroNumber {
  const { price } = item;
  return price;
}

export function countBesideAKey(name: string): NamedItem {
  let count: number = 0;
  count = 1;
  return { name, price: count };
}

export function countBeforeACall(view: { readonly count: PositiveOrZeroNumber }, change: () => void): PositiveOrZeroNumber {
  const count = view.count;
  change();
  return count;
}

export function lastPrice(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let last: PositiveOrZeroNumber = 0;
  for (const price of prices) {
    if (price !== 0) {
      last = price;
    }
  }
  return last;
}
