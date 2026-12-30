import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: number };

export function afterAWrite(item: Item): PositiveOrZeroNumber {
  item.price = 5;
  return item.price;
}

export function afterAThrowingGuard(item: Item): PositiveOrZeroNumber {
  if (!Number.isFinite(item.price) || item.price < 0) {
    throw new RangeError("invalid price");
  }
  return item.price;
}

export function afterAWriteToANewObject(): PositiveOrZeroNumber {
  const item: Item = { price: -1 };
  item.price = 1;
  return item.price;
}

export function afterATemplate(item: Item): PositiveOrZeroNumber {
  if (!Number.isFinite(item.price) || item.price < 0) {
    return 0;
  }
  console.log(`${1}`);
  return item.price;
}
export function afterAWriteWrong(item: Item): PositiveOrZeroNumber {
  item.price = -5;
  return item.price;
}
