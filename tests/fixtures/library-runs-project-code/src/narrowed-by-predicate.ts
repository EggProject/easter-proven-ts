import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Box { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function isNumber(value: Box | number): value is number { return true; }
function lower(value: Box | number): void {
  if (isNumber(value)) { const hidden: number = value; const open: unknown = hidden; (open as Box).price = 0; }
}
export function use(): PositiveOrZeroNumber {
  const box: Box = { price: 5 };
  lower(box);
  return box.price - 5;
}
