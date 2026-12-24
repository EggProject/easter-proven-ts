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

// The plugin writes a field name and a string literal type into its checks as a
// JavaScript string in double quotation marks. A quotation mark, a backslash, a
// carriage return or a line feed cannot stand there as it is; U+2028 can since
// ECMAScript 2019.
interface SpecialNames {
  readonly 'quote"in name': PositiveOrZeroNumber;
  readonly "back\\slash": PositiveOrZeroNumber;
  readonly "line\r\nbreak": PositiveOrZeroNumber;
  readonly "separator\u2028here": PositiveOrZeroNumber;
}

export function specialNames(names: SpecialNames): boolean {
  return names["back\\slash"] === names["line\r\nbreak"];
}

// The declared result of a callback is a hypothesis, so a callback that breaks
// it reaches the check of the return value.
export function specialFrom(read: () => SpecialNames): SpecialNames {
  return read();
}

// A JavaScript string can hold a lone surrogate, but UTF-8, the encoding of the
// emitted file, has no bytes for it.
interface LoneSurrogates {
  readonly "required\uD800name": PositiveOrZeroNumber;
  readonly "optional\uD800name"?: PositiveOrZeroNumber;
  readonly mark: "\uD800";
}

export function loneSurrogates(names: LoneSurrogates): boolean {
  return names["required\uD800name"] > 0;
}
