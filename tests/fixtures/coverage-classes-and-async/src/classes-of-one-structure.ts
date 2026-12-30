import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Tea {
  price: PositiveOrZeroNumber = 1;
}
class Milk {
  price: PositiveOrZeroNumber = 1;
}
function priceOf(tea: Tea): number {
  return tea.price;
}
export function made(): Tea {
  return new Milk();
}
export function passed(): number {
  return priceOf(new Milk());
}
class Water {
  price: number = 1;
}
export function madeWrong(): Tea {
  return new Water();
}
export function passedWrong(): number {
  return priceOf(new Water());
}
