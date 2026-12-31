import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  let count: number = 1;
  const item = {
    set price(value: number) {
      count = value;
    },
  };
  item.price = 2;
  return count;
}
