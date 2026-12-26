import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
interface Read {
  readonly price: number;
}
const kept: { price: number }[] = [];
function keep(first?: Read, second?: { price: number }): void {
  if (first !== undefined && second !== undefined) {
    kept.push(second);
  }
}
export function storedWrong(list: Read[]): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  keep(...(list as []), item);
  for (const one of kept) {
    one.price = -1;
  }
  return item.price;
}
function total(count: number, item: Read): number {
  return count + item.price;
}
export function counted(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  total(...[1], item);
  return item.price;
}
