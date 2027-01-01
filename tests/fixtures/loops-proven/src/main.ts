import type {
  PositiveOrZeroNumber,
  PositiveInteger,
} from "@easter-proven-ts/types";

// Each function is proven only because the prover infers a loop invariant:
// Houdini keeps the library conditions and the loop conditions that hold on
// entry and after every iteration, and Spacer finds a boolean combination of
// them when no conjunction is enough.

type Item = {
  readonly price: PositiveOrZeroNumber;
  readonly quantity: PositiveInteger;
};

// for...of: the guard keeps the sum finite, so PositiveOrZeroNumber holds for total.
export function guardedTotal(items: readonly Item[]): PositiveOrZeroNumber {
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
export function largest(
  values: readonly PositiveOrZeroNumber[],
): PositiveOrZeroNumber {
  let best = 0;
  for (let index = 0; index < values.length; index++) {
    const value = values[index];
    if (value > best) {
      best = value;
    }
  }
  return best;
}

// while: halving keeps a PositiveOrZeroNumber a PositiveOrZeroNumber.
export function halveUntilSmall(
  amount: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  let current = amount;
  while (current > 1) {
    current = current / 2;
  }
  return current;
}

// do...while: the body runs once before the condition; PositiveInteger holds
// at the start of every iteration.
export function countDown(start: PositiveInteger): PositiveOrZeroNumber {
  let current = start;
  do {
    current = current - 1;
  } while (current > 10);
  return current;
}

// forEach: the callback is the body of a loop over the elements.
export function forEachTotal(items: readonly Item[]): PositiveOrZeroNumber {
  let total = 0;
  items.forEach((item: Item): void => {
    const next = total + item.price;
    if (next !== Infinity) {
      total = next;
    }
  });
  return total;
}

// Spacer: last is PositiveOrZeroNumber only once seen is true, an implication that
// no conjunction of the candidates expresses.
export function lastValid(values: readonly number[]): PositiveOrZeroNumber {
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

// index is at most 2^53 - 1, and adding it to the largest finite number rounds
// back to that number: total never becomes Infinity.
export function sumTo(limit: PositiveInteger): PositiveOrZeroNumber {
  let total = 0;
  for (let index = 1; index <= limit; index++) {
    total = total + index;
  }
  return total;
}

// up and down are always equal: the invariant compares the two.
export function pairedCounts(values: readonly number[]): PositiveOrZeroNumber {
  let up = 0;
  let down = 0;
  for (const value of values) {
    if (value === value) {
      up = up + 1;
      down = down + 1;
    }
  }
  return up - down;
}

// The break leaves the loop with the count of the iterations before it.
export function firstNegativeIndex(
  values: readonly number[],
): PositiveOrZeroNumber {
  let found = 0;
  for (const value of values) {
    if (value < 0) {
      break;
    }
    found = found + 1;
  }
  return found;
}

// The only element is PositiveOrZeroNumber, so last is too. Written out, the loop has one
// iteration, and its element is values[0].
export function onlyElement(values: readonly number[]): PositiveOrZeroNumber {
  if (values.length !== 1 || !(Number.isFinite(values[0]) && values[0] >= 0)) {
    return 0;
  }
  let last = 0;
  for (const value of values) {
    last = value;
  }
  return last;
}

// count is 0 or 1, which the numbers in the code of the loop give as an invariant. The
// second loop starts from it.
export function laterLoop(values: readonly number[]): PositiveOrZeroNumber {
  let count = 0;
  for (const value of values) {
    count = 1 - count;
  }
  let total = count;
  for (const value of values) {
    total = total * 1;
  }
  return total;
}

// One of the two is 0 and the other one 1: Spacer finds the invariant that joins the two cases.
export function rotated(values: readonly number[]): PositiveOrZeroNumber {
  let up = 0;
  let down = 1;
  for (const value of values) {
    const before = up;
    up = down;
    down = before;
  }
  return up + down - 1;
}

// up is the number of iterations, and down is 10 minus that number, so their sum stays 10.
export function constantSum(values: readonly number[]): PositiveOrZeroNumber {
  let up = 0;
  let down = 10;
  for (const value of values) {
    up = up + 1;
    down = down - 1;
  }
  return up + down - 10;
}
