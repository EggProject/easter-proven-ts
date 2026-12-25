import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare class Shop {
  lowest(): PositiveOrZeroNumber;
}

export function ofClass(): number {
  const price: PositiveOrZeroNumber = new Shop().lowest();
  return price;
}
