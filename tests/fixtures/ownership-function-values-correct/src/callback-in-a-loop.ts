import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export function total(values: { value: number }[], look: (one: { value: number }) => void): number {
  let sum = 0;
  for (const item of values) {
    look(item);
    sum += item.value;
  }
  return sum;
}
