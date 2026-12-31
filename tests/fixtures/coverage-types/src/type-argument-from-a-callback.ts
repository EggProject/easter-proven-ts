import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
function visited<Type>(list: Type[], visit: (value: Type) => void): Type[] {
  console.log(visit.name);
  return list;
}
export function added(): void {
  visited([], (item: Item): void => {
    console.log(item);
  }).push({ price: 1 });
}
export function addedWrong(): void {
  visited([], (item: Item): void => {
    console.log(item);
  }).push({ price: -1 });
}
