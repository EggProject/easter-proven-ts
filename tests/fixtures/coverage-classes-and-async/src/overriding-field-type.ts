import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  readonly price: PositiveOrZeroNumber = 1;
}
export class Tea extends Item {
  override readonly price: number = 1;
}
class Milk extends Item {
  override readonly price: PositiveOrZeroNumber = 2;
}
export function read(): Item {
  return new Milk();
}
export function readWrong(): Item {
  return new Tea();
}
