import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
function lower(item: { price: number }): void {
  item.price = -1;
}
function read(item: Item): PositiveOrZeroNumber {
  return item.price;
}
export function readWrong(): PositiveOrZeroNumber {
  const item: Item = { price: 1 };
  let found: PositiveOrZeroNumber = 0;
  for (let pass = 0; pass < 2; pass += 1) {
    found = read(item);
    lower(item);
  }
  return found;
}
export function readNew(): PositiveOrZeroNumber {
  let found: PositiveOrZeroNumber = 0;
  for (let pass = 0; pass < 2; pass += 1) {
    const item: Item = { price: 1 };
    found = read(item);
    lower(item);
  }
  return found;
}
