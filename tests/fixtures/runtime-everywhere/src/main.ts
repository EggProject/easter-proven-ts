import type { NonEmptyString, PositiveOrZeroNumber, Percent, PositiveInteger } from "@easter-proven-ts/types";

// Not exported: entry and exit checks still apply.
function double(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const sum = value + value;
  if (sum === Infinity) {
    throw new RangeError("too large");
  }
  return sum;
}

export const half = (value: PositiveOrZeroNumber): PositiveOrZeroNumber => value / 2;

export const greet = function (name: NonEmptyString): NonEmptyString {
  return "Hello, " + name;
};

export class Cart {
  private count: PositiveInteger;
  constructor(count: PositiveInteger) {
    this.count = count;
  }
  add(quantity: PositiveInteger): boolean {
    return quantity > this.count;
  }
  discounted(price: PositiveOrZeroNumber, off: Percent): PositiveOrZeroNumber {
    const cut = (price * off) / 100;
    return price - cut >= 0 ? price - cut : 0;
  }
}

export function optional(value?: PositiveInteger): boolean {
  return value === undefined;
}

export function callDouble(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return double(value);
}
