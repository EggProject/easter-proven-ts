import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
class Money { price: number = 5; }
function lower(value: Money | string): void {
  if (value instanceof Money) { return; }
  const parts: unknown[] = [value];
  for (const part of parts) {
    if (typeof part === "object" && part !== null && "price" in part) { part.price = 0; }
  }
}
export function use(): PositiveOrZeroNumber {
  const box: Money = { price: 5 };
  lower(box);
  return box.price - 5;
}
