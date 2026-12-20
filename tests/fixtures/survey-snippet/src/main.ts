import type { NonNegative, Owned } from "@easter-proven-ts/types";

function identity<Type>(value: Owned<Type>): Type {
  return value;
}

// The survey snippet. Rule 1 requires the callback's types. The sum of two
// finite NonNegative values can overflow to Infinity, which is not
// NonNegative: z3 disproves it with a counterexample.
export function overflowing(amount: NonNegative): NonNegative {
  const amounts = [amount];
  const passed = identity(amount);
  const mapped = amounts.map((element: NonNegative): NonNegative => element);
  return mapped[0] + passed;
}

// The same with the overflow guarded: proven.
export function guarded(amount: NonNegative): NonNegative {
  const amounts = [amount];
  const passed = identity(amount);
  const mapped = amounts.map((element: NonNegative): NonNegative => element);
  const sum = mapped[0] + passed;
  if (sum === Infinity) {
    throw new RangeError("sum too large");
  }
  return sum;
}
