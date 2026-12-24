import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Basket {
  readonly total: PositiveOrZeroNumber = 0;
  totalOf(other: this): PositiveOrZeroNumber {
    return other.total;
  }
  totalOfWrong(other: this): PositiveOrZeroNumber {
    return other.total - 1;
  }
}
