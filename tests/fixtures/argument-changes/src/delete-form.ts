import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Part {
  price?: number;
}
function f(part: Part): void {
  delete part.price;
}
export function use(): PositiveOrZeroNumber {
  const part: Part = { price: 5 };
  f(part);
  return part.price === undefined ? -1 : 0;
}
