import type { PositiveOrZeroNumber, Owned } from "@easter-proven-ts/types";

export function identity<Type>(value: Owned<Type>): Type {
  return value;
}

// TypeScript sees PositiveOrZeroNumber as number; the plugin tracks the condition.
export function throughConst(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const copy = value;
  const again = copy;
  return again;
}

// A generic call returns one of its arguments of its generic type.
export function throughGeneric(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return identity(value);
}

// An array literal does not lose the facts of its elements.
export function throughArray(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const box = [value];
  return value;
}
