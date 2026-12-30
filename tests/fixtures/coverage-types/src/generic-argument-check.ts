import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box<Value> {
  readonly value: Value;
}
function opened(box: Box<PositiveOrZeroNumber>): number {
  return box.value;
}
export function boxed(): number {
  return opened({ value: 1 });
}
export function boxedWrong(): number {
  return opened({ value: -1 });
}
