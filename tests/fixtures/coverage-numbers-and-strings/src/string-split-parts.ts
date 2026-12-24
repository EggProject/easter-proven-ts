import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function partsWithLimit(text: string): PositiveOrZeroNumber {
  return 3 - text.split(",", 3).length;
}

export function partsWithLimitWrong(text: string): PositiveOrZeroNumber {
  return 2 - text.split(",", 3).length;
}

export function noPartsWrong(text: string): PositiveOrZeroNumber {
  return text.split(",", 0).length - 1;
}

export function secondWord(text: string): NonEmptyString {
  const second = text.split(",")[1];
  return second === undefined || second.length === 0 ? "none" : second;
}

export function secondWordWrong(text: string): NonEmptyString {
  const second = text.split(",")[1];
  return second === undefined ? "none" : second;
}

export function thirdWordWrong(text: string): NonEmptyString {
  const third = text.split(",")[2];
  return third === undefined ? "none" : third;
}

export function valueOfPair(text: string): string {
  const parts = text.split("=");
  if (parts.length !== 2) {
    throw new RangeError("not a pair");
  }
  return parts[1];
}

export function valueOfPairWrong(text: string): string {
  const parts = text.split("=");
  return parts[1];
}
