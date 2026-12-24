import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  price(): PositiveOrZeroNumber {
    return 1;
  };
  priceWrong(): PositiveOrZeroNumber {
    return -1;
  };
}
