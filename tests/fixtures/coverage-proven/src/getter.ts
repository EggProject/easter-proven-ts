import type { NonNegative } from "@easter-proven-ts/types";

export class Fee {
  get amount(): NonNegative {
    const base = 2;
    return base - 1;
  }
}

export class FeeWrong {
  get amount(): NonNegative {
    const base = 2;
    return base - 3;
  }
}
