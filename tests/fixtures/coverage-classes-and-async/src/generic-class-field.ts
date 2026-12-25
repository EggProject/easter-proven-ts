import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Box<Value> {
  constructor(public value: Value) {}
}
export function changed(box: Box<PositiveOrZeroNumber>): void {
  box.value = 1;
}
export function changedWrong(box: Box<PositiveOrZeroNumber>): void {
  box.value = -1;
}
