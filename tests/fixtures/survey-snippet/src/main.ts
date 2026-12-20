import type { NonNegative } from "@ts-contracts/types";

function id<T>(x: T): T {
  return x;
}

// The survey snippet. Rule 1 requires the callback's types. The sum of two
// finite NonNegative values can overflow to Infinity, which is not
// NonNegative: z3 disproves it with a counterexample.
export function f(nn: NonNegative): NonNegative {
  const xs = [nn];
  const y = id(nn);
  const zs = xs.map((v: NonNegative): NonNegative => v);
  return zs[0] + y;
}

// The same with the overflow guarded: proven.
export function g(nn: NonNegative): NonNegative {
  const xs = [nn];
  const y = id(nn);
  const zs = xs.map((v: NonNegative): NonNegative => v);
  const sum = zs[0] + y;
  if (sum === Infinity) {
    throw new RangeError("sum too large");
  }
  return sum;
}
