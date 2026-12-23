import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };

export function scheduled(): number {
  const item: Item = { price: 1 };
  const price = item.price;
  setTimeout((): void => {
    item.price = 2;
  }, 1000);
  return price;
}
