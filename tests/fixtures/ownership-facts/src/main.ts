import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };
type Priced = { readonly price: PositiveOrZeroNumber };
type Log = { entries: PositiveOrZeroNumber[] };

// A correct transfer: the new item moves into the cart, and the caller reads
// it back through the cart that addItem returns.

function addItem(cart: Owned<Cart>, item: Owned<Item>): Cart {
  cart.items.push(item);
  return cart;
}

export function transfer(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const cart: Cart = { items: [] };
  const filled = addItem(cart, { price });
  return filled.items.length > 0 ? filled.items[0].price : 0;
}

// A readonly borrow: record can change only its log, which ownership proves
// is not item, so item.price is still 5 after the call.

function record(log: Log, view: Priced): void {
  log.entries.push(view.price);
}

export function keptAcrossAReadonlyBorrow(log: Log): PositiveOrZeroNumber {
  const item = { price: 5 };
  record(log, item);
  return item.price - 5;
}

// A mutable borrow: after discount the caller knows what the contract of its
// parameter guarantees when it returns, and nothing it knew before.

function discount(target: Item): void {
  target.price = target.price / 2;
}

export function recomputedAfterAMutableBorrow(item: { price: number }): PositiveOrZeroNumber {
  if (!Number.isFinite(item.price) || item.price < 0) {
    return 0;
  }
  discount(item);
  return item.price;
}

export function forgottenAfterAMutableBorrow(item: Item): PositiveOrZeroNumber {
  const before = item.price;
  discount(item);
  return before - item.price;
}
