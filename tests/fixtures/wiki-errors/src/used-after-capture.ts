import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export function scheduled(): number {
  const item: Item = { price: 1 };
  setTimeout((): void => {
    item.price = 2;
  }, 1000);
  return item.price;
}
