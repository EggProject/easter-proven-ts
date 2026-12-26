import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
class Box { price: number = 5; }
function lower(value: Box | number): void {
  if (value instanceof Box) { return; }
  const open: unknown = value;
  if (typeof open === "object" && open !== null && "price" in open) { open.price = 0; }
}
export function use(): PositiveOrZeroNumber {
  const box: Box = { price: 5 };
  lower(box);
  return box.price - 5;
}
