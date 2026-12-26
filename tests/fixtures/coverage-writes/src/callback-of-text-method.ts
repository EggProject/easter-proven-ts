import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changedByCallbackWrong(item: {
  price: number;
}): PositiveOrZeroNumber {
  if (!(item.price >= 0 && item.price < 9)) {
    return 0;
  }
  "a".replace("a", (): string => {
    item.price = -1;
    return "";
  });
  return item.price;
}
