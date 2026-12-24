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

export function partsBy(text: string, separator: string): PositiveOrZeroNumber {
  return separator.length > 0 ? text.split(separator).length - 1 : 0;
}

export function partsByWrong(text: string, separator: string): PositiveOrZeroNumber {
  return text.split(separator).length - 1;
}

export function threePartsWrong(text: string): PositiveOrZeroNumber {
  return text.split(",").length === 3 ? -1 : 1;
}

export function plainName(name: string): PositiveOrZeroNumber {
  const second = name.split(",")[1];
  if (second === undefined) {
    return 1;
  }
  return name === "Ann" ? -1 : 1;
}
