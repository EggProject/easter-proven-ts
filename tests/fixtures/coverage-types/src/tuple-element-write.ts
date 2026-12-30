import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function ofAParameter(pair: [PositiveOrZeroNumber, PositiveOrZeroNumber]): void {
  pair[0] = -1;
}
export function ofAField(box: { pair: [PositiveOrZeroNumber, PositiveOrZeroNumber] }): void {
  box.pair[1] = -1;
}
export function ofAnElement(rows: [PositiveOrZeroNumber][]): void {
  rows[0]![0] = -1;
}
export function ofAnyPosition(pair: [PositiveOrZeroNumber, PositiveOrZeroNumber], index: number): void {
  pair[index] = -1;
}
export function ofAParameterRight(pair: [PositiveOrZeroNumber, PositiveOrZeroNumber]): void {
  pair[0] = 2;
}
