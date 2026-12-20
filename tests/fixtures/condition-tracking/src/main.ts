import type { NonNegative, Owned } from "@easter-proven-ts/types";

export function identity<Type>(value: Owned<Type>): Type {
  return value;
}

// TypeScript sees NonNegative as number; the plugin tracks the condition.
export function throughConst(value: NonNegative): NonNegative {
  const copy = value;
  const again = copy;
  return again;
}

// A generic call returns one of its arguments of its generic type.
export function throughGeneric(value: NonNegative): NonNegative {
  return identity(value);
}

// An array literal does not lose the facts of its elements.
export function throughArray(value: NonNegative): NonNegative {
  const box = [value];
  return value;
}
