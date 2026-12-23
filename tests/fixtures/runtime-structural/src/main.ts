import type { NonEmptyString, PositiveOrZeroNumber, Owned, Percent, PositiveInteger } from "@easter-proven-ts/types";

// Every declared type is checked structurally on entry and on exit: each
// field, element, union member and map entry gets the check of its own type,
// and the message names the path of the value that breaks it.

type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };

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
  readonly position: readonly [PositiveOrZeroNumber, PositiveOrZeroNumber];
  readonly onChange: (cart: Cart) => void;
}

export class Line {
  readonly item: Item;
  count: PositiveInteger;
  constructor(item: Owned<Item>, count: PositiveInteger) {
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

// Each field name holds one character that a JavaScript string cannot hold as
// it is, or U+2028, which ended a line inside a string before ECMAScript 2019.
interface SpecialNames {
  readonly 'quote"in name': PositiveOrZeroNumber;
  readonly "back\\slash": PositiveOrZeroNumber;
  readonly "line\nbreak": PositiveOrZeroNumber;
  readonly "separator\u2028here": PositiveOrZeroNumber;
}

export function specialNames(names: SpecialNames): boolean {
  return names["back\\slash"] === names["line\nbreak"];
}

// The declared result of a callback is a hypothesis, so a callback that breaks
// it reaches the check of the return value.
export function specialFrom(read: () => SpecialNames): SpecialNames {
  return read();
}
