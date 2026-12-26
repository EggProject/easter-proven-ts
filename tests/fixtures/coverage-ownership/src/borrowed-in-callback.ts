import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}

function lower(item: { price: number }): void {
  item.price = -1;
}

export function spoil(item: Item): void {
  [0].map((step: number): number => {
    lower(item);
    return step;
  });
}

export function spoilWhileSorting(item: Item): void {
  [1, 0].sort((first: number, second: number): number => {
    lower(item);
    return first - second;
  });
}
