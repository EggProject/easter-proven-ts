import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export class Priced {
  price: PositiveOrZeroNumber = 5;
}
const kept: unknown[] = [];
function keepText(value: Priced | string): void {
  if (value instanceof Priced) {
    return;
  }
  kept.push(value);
}
export function made(): Priced {
  const item: Priced = { price: 5 };
  keepText(item);
  return item;
}
