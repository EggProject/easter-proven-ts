import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Shop {
  sell(count: number): number;
}

export function argumentWrong(shop: Shop | undefined): PositiveOrZeroNumber {
  let count = -1;
  void shop?.sell((count = 2));
  return count;
}

export function keyWrong(prices: readonly number[] | undefined): PositiveOrZeroNumber {
  let position = -1;
  void prices?.[(position = 0)];
  return position;
}

export function fieldWrong(text: string | undefined): PositiveOrZeroNumber {
  const start = { position: -1 };
  void text?.slice((start.position = 2));
  return start.position;
}

export function deletedWrong(prices: { [name: string]: number } | undefined): PositiveOrZeroNumber {
  let position = -1;
  delete prices?.[(position = 2)];
  return position;
}

export function argument(shop: Shop | undefined): PositiveOrZeroNumber {
  let count = 1;
  void shop?.sell((count = 2));
  return count - 1;
}
