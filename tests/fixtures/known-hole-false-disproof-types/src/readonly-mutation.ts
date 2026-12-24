import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function item(): Item {
  const result: { price: number } = { price: 1 };
  const kept: Item = result;
  result.price = 2;
  return kept;
}
export function itemWrong(): Item {
  const result: { price: number } = { price: 1 };
  const kept: Item = result;
  result.price = -1;
  return kept;
}
export function itemWrittenBefore(): Item {
  const result: { price: number } = { price: 1 };
  result.price = 2;
  const kept: Item = result;
  return kept;
}
