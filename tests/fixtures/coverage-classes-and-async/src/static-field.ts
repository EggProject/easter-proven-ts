import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Limits {
  static readonly lowest: PositiveOrZeroNumber = 0;
}

export class LimitsWrong {
  static readonly lowest: PositiveOrZeroNumber = -1;
}
