import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  switch (amount) {
    case 0:
      return 0;
    default:
      return amount > 0 ? amount : -1;
  }
}

export function onlyFive(count: number): PositiveOrZeroNumber {
  switch (count) {
    case 5:
      break;
    default:
      throw new RangeError("not five");
  }
  return count;
}

export function ofBothKinds(isFree: boolean): PositiveOrZeroNumber {
  switch (isFree) {
    case true:
      return 0;
    case false:
      return 1;
    default:
      return -1;
  }
}

export function keptWrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  switch (amount) {
    case 0:
      return 0;
    default:
      return amount > 1 ? amount : -1;
  }
}

export function onlyFiveWrong(count: number): PositiveOrZeroNumber {
  switch (count) {
    case 5:
    case -5:
      break;
    default:
      throw new RangeError("not five");
  }
  return count;
}

export function ofOneKindWrong(isFree: boolean): PositiveOrZeroNumber {
  switch (isFree) {
    case true:
      return 0;
    default:
      return -1;
  }
}
