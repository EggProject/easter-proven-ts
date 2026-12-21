import type { NonNegative } from "@easter-proven-ts/types";

export class Limits {
  static readonly lowest: NonNegative = 0;
}

export class LimitsWrong {
  static readonly lowest: NonNegative = -1;
}
