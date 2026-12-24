import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Box<Value> {
  constructor(readonly value: Value) {}
}
export function boxed(): Box<PositiveOrZeroNumber> {
  return new Box<PositiveOrZeroNumber>(1);
}
export function boxedWrong(): Box<PositiveOrZeroNumber> {
  return new Box<PositiveOrZeroNumber>(-1);
}
