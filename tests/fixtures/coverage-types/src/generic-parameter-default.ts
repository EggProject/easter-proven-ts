import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box<Value = PositiveOrZeroNumber> {
  readonly value: Value;
}
export function boxed(): Box {
  return { value: 1 };
}

export function boxedWrong(): Box {
  return { value: -1 };
}
