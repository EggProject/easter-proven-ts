import type { NonEmptyString, NonNegative, Owned, Percent, PositiveInt } from "@easter-proven-ts/types";

// Every declared type is checked structurally on entry and on exit: each
// field, element, union member and map entry gets the check of its own type,
// and the message names the path of the value that breaks it.

type Item = { readonly sku: NonEmptyString; readonly price: NonNegative; readonly quantity: PositiveInt };

interface Named {
  readonly name: NonEmptyString;
}

interface Customer extends Named {
  readonly discount?: Percent;
}

type Status = "open" | "paid";

interface Cart {
  readonly customer: Customer;
  readonly items: readonly Item[];
  readonly status: Status;
  readonly coupons: ReadonlyMap<NonEmptyString, Percent>;
  readonly labels: ReadonlySet<NonEmptyString>;
  readonly position: readonly [NonNegative, NonNegative];
  readonly onChange: (cart: Cart) => void;
}

export class Line {
  readonly item: Item;
  count: PositiveInt;
  constructor(item: Owned<Item>, count: PositiveInt) {
    this.item = item;
    this.count = count;
  }
}

export function itemCount(cart: Cart): number {
  return cart.items.length;
}

export function firstOrNothing(item: Item | undefined): boolean {
  return item === undefined;
}

export function lineCount(line: Line): number {
  return line.count;
}

export function echo(item: Owned<Item>): Item {
  return item;
}
