import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  lowered(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return price / 2;
  }
  loweredWrong(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return price - 1;
  }
}
