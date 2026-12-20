import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@ts-contracts/types";

// Not exported: entry and exit checks still apply.
function double(x: NonNegative): NonNegative {
  const sum = x + x;
  if (sum === Infinity) {
    throw new RangeError("too large");
  }
  return sum;
}

export const half = (x: NonNegative): NonNegative => x / 2;

export const greet = function (name: NonEmptyString): NonEmptyString {
  return "Hello, " + name;
};

export class Cart {
  private count: PositiveInt;
  constructor(count: PositiveInt) {
    this.count = count;
  }
  add(qty: PositiveInt): boolean {
    return qty > this.count;
  }
  discounted(price: NonNegative, off: Percent): NonNegative {
    const cut = (price * off) / 100;
    return price - cut >= 0 ? price - cut : 0;
  }
}

export function optional(x?: PositiveInt): boolean {
  return x === undefined;
}

export function callDouble(x: NonNegative): NonNegative {
  return double(x);
}

// `as` gets no special handling: the entry check of half() still runs.
export function castCaller(): boolean {
  const v = -5 as NonNegative;
  return half(v) > 0;
}
