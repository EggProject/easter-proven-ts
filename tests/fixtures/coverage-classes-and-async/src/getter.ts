import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Fee {
  get amount(): PositiveOrZeroNumber {
    const base = 2;
    return base - 1;
  }
}

export class FeeWrong {
  get amount(): PositiveOrZeroNumber {
    const base = 2;
    return base - 3;
  }
}
