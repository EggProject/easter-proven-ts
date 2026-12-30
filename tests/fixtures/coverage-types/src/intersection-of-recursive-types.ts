import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Priced {
  price: PositiveOrZeroNumber;
  next?: Priced;
}
interface Named {
  name: string;
  next?: Named;
}
type Item = Priced & Named;

export function made(): Item {
  return { name: "tea", price: 1, next: { name: "cup", price: 2 } };
}
export function madeWrong(): Item {
  return { name: "tea", price: 1, next: { name: "cup", price: 2, next: { name: "jug", price: -1 } } };
}
export function given(item: Item): Item {
  return item;
}
