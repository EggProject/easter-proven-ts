import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
class Box { price: number = 5; }
const shared: Box = { price: 5 };
function lower(value: Box | string): void {
  if (value instanceof Box) { return; }
  const texts: string[] = [value];
  const open: unknown = texts[0];
  if (typeof open === "object" && open !== null && "price" in open) { open.price = 0; }
}
export function use(): PositiveOrZeroNumber {
  if (shared.price !== 5) { return 0; }
  lower(shared);
  return shared.price - 5;
}
