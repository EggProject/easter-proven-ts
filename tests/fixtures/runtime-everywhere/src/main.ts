import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@easter-proven-ts/types";

// Not exported: entry and exit checks still apply.
function double(value: NonNegative): NonNegative {
  const sum = value + value;
  if (sum === Infinity) {
    throw new RangeError("too large");
  }
  return sum;
}

export const half = (value: NonNegative): NonNegative => value / 2;

export const greet = function (name: NonEmptyString): NonEmptyString {
  return "Hello, " + name;
};

export class Cart {
  private count: PositiveInt;
  constructor(count: PositiveInt) {
    this.count = count;
  }
  add(quantity: PositiveInt): boolean {
    return quantity > this.count;
  }
  discounted(price: NonNegative, off: Percent): NonNegative {
    const cut = (price * off) / 100;
    return price - cut >= 0 ? price - cut : 0;
  }
}

export function optional(value?: PositiveInt): boolean {
  return value === undefined;
}

export function callDouble(value: NonNegative): NonNegative {
  return double(value);
}
