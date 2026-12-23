import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

export function identity<Type>(value: Owned<Type>): Type {
  return value;
}

// Each function uses a propagated PositiveOrZeroNumber wrongly: z3 finds a counterexample.

export function letMinus(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let current = value;
  current = current - 1;
  return current;
}

export function genericMinus(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return identity(value) - 1;
}

export function arrayMinus(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const values = [value];
  return values[0] - 1;
}

export function forOfMinus(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  for (const element of [value]) {
    return element - 1;
  }
  return 0;
}

export function mapArgument(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const values = [value - 1];
  const mapped = values.map((element: PositiveOrZeroNumber): PositiveOrZeroNumber => element);
  return value;
}
