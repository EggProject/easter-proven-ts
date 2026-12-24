import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function settled(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  try {
    console.log("started");
  } finally {
    console.log("settled");
  }
  return amount;
}

export function testedFirst(price: number): PositiveOrZeroNumber {
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return price;
}

export function testedOneAfterTheOther(value: number): PositiveOrZeroNumber {
  if (value === 5) {
    return 5;
  }
  if (!Number.isFinite(value) || value < 0) {
    throw new RangeError("invalid value");
  }
  return value;
}

export function returnedInTheBranch(value: number, isFree: boolean): PositiveOrZeroNumber {
  if (isFree) {
    if (!Number.isFinite(value) || value < 0) {
      return 0;
    }
    return value;
  }
  return 1;
}

export function lengthOfACharacter(): PositiveOrZeroNumber {
  const count = "\u{1F600}".length;
  if (count < 2) {
    throw new RangeError("text too short");
  }
  return count - 2;
}

export function keptInATry(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  try {
    return price;
  } catch {
    throw new RangeError("no price");
  }
}
