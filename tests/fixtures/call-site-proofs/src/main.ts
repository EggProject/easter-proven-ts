import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function applyDiscount(total: PositiveOrZeroNumber, discount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return discount >= total ? 0 : total - discount;
}

// Proven: a parameter and a literal satisfy the parameter contracts.
export function proven(total: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return applyDiscount(total, 5);
}

// Disproved at the call: -5 is not PositiveOrZeroNumber.
export function negative(total: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return applyDiscount(total, -5);
}

// Disproved at the call: Infinity is not PositiveOrZeroNumber.
export function infinite(): PositiveOrZeroNumber {
  return applyDiscount(Infinity, 1);
}

// Not proven: the prover does not analyse Number(raw).
export function untracked(raw: string): PositiveOrZeroNumber {
  return applyDiscount(Number(raw), 0);
}

// Proven thanks to the guard.
export function guarded(raw: string): PositiveOrZeroNumber {
  const total = Number(raw);
  if (!Number.isFinite(total) || total < 0) {
    throw new RangeError("bad total");
  }
  return applyDiscount(total, 0);
}

// Variables declared with a contract type are proven too.
export function annotated(total: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const half: PositiveOrZeroNumber = total / 2;
  const less: PositiveOrZeroNumber = total - 1;
  return half;
}

// A cast does not change the value: the call is disproved.
export function cast(): PositiveOrZeroNumber {
  return applyDiscount(-5 as PositiveOrZeroNumber, 0);
}

// Calls at the top level of a module are proven as well.
export const sample = applyDiscount(10, -1);
