import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function fiveOrZero(count: number): PositiveOrZeroNumber {
  switch (count) {
    case 5:
      return count;
    default:
      return 0;
  }
}

export function keptAfterACase(count: number, isTested: boolean): PositiveOrZeroNumber {
  switch (isTested) {
    case true:
      if (!Number.isFinite(count) || count < 0) {
        throw new RangeError("invalid count");
      }
      break;
    default:
      return 0;
  }
  return count;
}

export function otherThanMinusOne(count: number): PositiveOrZeroNumber {
  switch (count) {
    case -1:
      return 0;
  }
  return count === -1 ? -1 : 1;
}

export function minusFiveWrong(amount: number): PositiveOrZeroNumber {
  switch (amount) {
    case -5:
      return amount;
    default:
      return 0;
  }
}

export function keptAfterACaseWrong(count: number, isTested: boolean): PositiveOrZeroNumber {
  switch (isTested) {
    case true:
      if (!Number.isFinite(count)) {
        throw new RangeError("invalid count");
      }
      break;
    default:
      return 0;
  }
  return count;
}

export function otherThanMinusOneWrong(count: number): PositiveOrZeroNumber {
  switch (count) {
    case -1:
      return 0;
  }
  return count === -2 ? -1 : 1;
}
