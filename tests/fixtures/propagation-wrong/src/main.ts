import type { NonNegative, Owned } from "@easter-proven-ts/types";

export function identity<Type>(value: Owned<Type>): Type {
  return value;
}

// Each function uses a propagated NonNegative wrongly: z3 finds a counterexample.

export function letMinus(value: NonNegative): NonNegative {
  let current = value;
  current = current - 1;
  return current;
}

export function genericMinus(value: NonNegative): NonNegative {
  return identity(value) - 1;
}

export function arrayMinus(value: NonNegative): NonNegative {
  const values = [value];
  return values[0] - 1;
}

export function forOfMinus(value: NonNegative): NonNegative {
  for (const element of [value]) {
    return element - 1;
  }
  return 0;
}

export function mapArgument(value: NonNegative): NonNegative {
  const values = [value - 1];
  const mapped = values.map((element: NonNegative): NonNegative => element);
  return value;
}
