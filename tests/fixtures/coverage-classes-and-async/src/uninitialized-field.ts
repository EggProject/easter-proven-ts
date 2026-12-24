import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  price!: PositiveOrZeroNumber;
}
export function read(): PositiveOrZeroNumber {
  return new Item().price;
}
