import type { NonNegative } from "@ts-contracts/types";

export function id<T>(value: T): T {
  return value;
}

// TypeScript sees NonNegative as number; the plugin tracks the condition.
export function throughConst(x: NonNegative): NonNegative {
  const copy = x;
  const again = copy;
  return again;
}

// Tracking through a generic call is not supported in phase 1: CP200.
export function throughGeneric(x: NonNegative): NonNegative {
  return id(x);
}

// Tracking through an array literal is phase 2: CP200.
export function throughArray(x: NonNegative): NonNegative {
  const box = [x];
  return x;
}
