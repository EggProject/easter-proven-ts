import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class PriceError extends Error {
  readonly price: PositiveOrZeroNumber = 1;
}
export class PriceErrorWrong extends Error {
  readonly price: PositiveOrZeroNumber = -1;
}
