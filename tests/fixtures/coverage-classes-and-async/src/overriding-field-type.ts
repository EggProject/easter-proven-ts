import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  readonly price: PositiveOrZeroNumber = 1;
}
export class Tea extends Item {
  override readonly price: number = 1;
}
export function read(): Item {
  return new Tea();
}
