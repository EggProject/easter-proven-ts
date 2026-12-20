import type { NonNegative, PositiveInt } from "@easter-proven-ts/types";

// Each function is proven only because the prover infers a loop invariant:
// Houdini keeps the library conditions and the loop conditions that hold on
// entry and after every iteration, and Spacer finds a boolean combination of
// them when no conjunction is enough.

type Item = { readonly price: NonNegative; readonly quantity: PositiveInt };

// for...of: the guard keeps the sum finite, so NonNegative holds for total.
export function guardedTotal(items: readonly Item[]): NonNegative {
  let total = 0;
  for (const item of items) {
    const next = total + item.price;
    if (next !== Infinity) {
      total = next;
    }
  }
  return total;
}

// for with an index: Number.isInteger(index), index >= 0 and the loop
// condition keep values[index] in bounds, so best is never undefined.
export function largest(values: readonly NonNegative[]): NonNegative {
  let best = 0;
  for (let index = 0; index < values.length; index++) {
    const value = values[index];
    if (value > best) {
      best = value;
    }
  }
  return best;
}

// while: halving keeps a NonNegative number NonNegative.
export function halveUntilSmall(amount: NonNegative): NonNegative {
  let current = amount;
  while (current > 1) {
    current = current / 2;
  }
  return current;
}

// do...while: the body runs once before the condition; PositiveInt holds
// at the start of every iteration.
export function countDown(start: PositiveInt): NonNegative {
  let current = start;
  do {
    current = current - 1;
  } while (current > 10);
  return current;
}

// forEach: the callback is the body of a loop over the elements.
export function forEachTotal(items: readonly Item[]): NonNegative {
  let total = 0;
  items.forEach((item: Item): void => {
    const next = total + item.price;
    if (next !== Infinity) {
      total = next;
    }
  });
  return total;
}

// Spacer: last is NonNegative only once seen is true, an implication that
// no conjunction of the candidates expresses.
export function lastValid(values: readonly number[]): NonNegative {
  let seen = false;
  let last = -1;
  for (const value of values) {
    if (Number.isFinite(value) && value >= 0) {
      seen = true;
      last = value;
    }
  }
  return seen ? last : 0;
}
