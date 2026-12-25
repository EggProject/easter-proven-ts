import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function describedWrong(
  item: { price: PositiveOrZeroNumber },
  value: { toString(): string },
): PositiveOrZeroNumber {
  if (item.price !== 5) {
    return 0;
  }
  const text = `${value}`;
  return item.price === 5 ? text.length : -1;
}
