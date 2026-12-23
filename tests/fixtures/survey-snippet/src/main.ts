import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

function identity<Type>(value: Owned<Type>): Type {
  return value;
}

// The survey snippet. Rule 1 requires the callback's types. The sum of two
// finite PositiveOrZeroNumber values can overflow to Infinity, which is not
// PositiveOrZeroNumber: z3 disproves it with a counterexample.
export function overflowing(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const amounts = [amount];
  const passed = identity(amount);
  const mapped = amounts.map((element: PositiveOrZeroNumber): PositiveOrZeroNumber => element);
  return mapped[0] + passed;
}

// The same with the overflow guarded: proven.
export function guarded(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const amounts = [amount];
  const passed = identity(amount);
  const mapped = amounts.map((element: PositiveOrZeroNumber): PositiveOrZeroNumber => element);
  const sum = mapped[0] + passed;
  if (sum === Infinity) {
    throw new RangeError("sum too large");
  }
  return sum;
}
