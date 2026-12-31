import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Good {
  price: PositiveOrZeroNumber;
}
interface Plain {
  price: number;
}
interface Shop {
  best: Good;
  draft: Plain;
}
class Shelf {
  best: Good = { price: 1 };
  get chosen(): Plain {
    return this.best;
  }
}
function chosen(shop: Shop, isBest: boolean): Plain {
  return isBest ? shop.best : shop.draft;
}
function best(shop: Shop): Good {
  return shop.best;
}
export function read(shop: Shop): number {
  return best(shop).price;
}
export function readUnderTheWeakerType(shop: Shop): PositiveOrZeroNumber {
  const one = chosen(shop, true);
  return one.price > 1 ? 1 : shop.best.price;
}
export function givenWrong(shop: Shop): PositiveOrZeroNumber {
  const one = chosen(shop, true);
  one.price = -1;
  return shop.best.price;
}
export function getterWrong(shelf: Shelf): PositiveOrZeroNumber {
  shelf.chosen.price = -1;
  return shelf.best.price;
}
export function patternWrong(shelf: Shelf): PositiveOrZeroNumber {
  const { chosen: one } = shelf;
  one.price = -1;
  return shelf.best.price;
}
export function parameterPatternWrong({ chosen: one }: Shelf): void {
  one.price = -1;
}
