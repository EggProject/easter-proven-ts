import type { NonNegative } from "@ts-contracts/types";

export function id<T>(value: T): T {
  return value;
}

// Each function uses a propagated NonNegative wrongly: z3 finds a counterexample.

export function letMinus(x: NonNegative): NonNegative {
  let y = x;
  y = y - 1;
  return y;
}

export function genericMinus(x: NonNegative): NonNegative {
  return id(x) - 1;
}

export function arrayMinus(x: NonNegative): NonNegative {
  const xs = [x];
  return xs[0] - 1;
}

export function forOfMinus(x: NonNegative): NonNegative {
  for (const v of [x]) {
    return v - 1;
  }
  return 0;
}

export function mapArgument(x: NonNegative): NonNegative {
  const xs = [x - 1];
  const ys = xs.map((v: NonNegative): NonNegative => v);
  return x;
}
