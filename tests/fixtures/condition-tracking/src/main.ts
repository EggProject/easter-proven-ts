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

// A generic call returns one of its arguments of type T.
export function throughGeneric(x: NonNegative): NonNegative {
  return id(x);
}

// An array literal does not lose the facts of its elements.
export function throughArray(x: NonNegative): NonNegative {
  const box = [x];
  return x;
}
