import type { NonNegative } from "@easter-proven-ts/types";

export function applyDiscount(total: NonNegative, discount: NonNegative): NonNegative {
  return discount >= total ? 0 : total - discount;
}

// Proven: a parameter and a literal satisfy the parameter contracts.
export function proven(total: NonNegative): NonNegative {
  return applyDiscount(total, 5);
}

// Disproved at the call: -5 is not NonNegative.
export function negative(total: NonNegative): NonNegative {
  return applyDiscount(total, -5);
}

// Disproved at the call: Infinity is not NonNegative.
export function infinite(): NonNegative {
  return applyDiscount(Infinity, 1);
}

// Not proven: the prover does not analyse Number(raw).
export function untracked(raw: string): NonNegative {
  return applyDiscount(Number(raw), 0);
}

// Proven thanks to the guard.
export function guarded(raw: string): NonNegative {
  const total = Number(raw);
  if (!Number.isFinite(total) || total < 0) {
    throw new RangeError("bad total");
  }
  return applyDiscount(total, 0);
}

// Variables declared with a contract type are proven too.
export function annotated(total: NonNegative): NonNegative {
  const half: NonNegative = total / 2;
  const less: NonNegative = total - 1;
  return half;
}

// A cast does not change the value: the call is disproved.
export function cast(): NonNegative {
  return applyDiscount(-5 as NonNegative, 0);
}

// Calls at the top level of a module are proven as well.
export const sample = applyDiscount(10, -1);
