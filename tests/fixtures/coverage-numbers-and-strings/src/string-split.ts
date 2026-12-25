import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function wordCount(text: string): PositiveOrZeroNumber {
  return text.split(" ").length - 1;
}

export function wordCountWrong(text: string): PositiveOrZeroNumber {
  return text.split(" ").length - 2;
}

export function firstWord(text: string): NonEmptyString {
  const first = text.split(",")[0];
  return first === undefined || first.length === 0 ? "none" : first;
}

export function firstPart(name: NonEmptyString): NonEmptyString {
  const parts = ("x" + name).split(",");
  const first = parts[0];
  return first === undefined ? "none" : first;
}

export function firstPartWrong(name: NonEmptyString): NonEmptyString {
  const parts = name.split(",");
  const first = parts[0];
  return first === undefined ? "none" : first;
}

export function partsWithoutLimit(text: string): PositiveOrZeroNumber {
  return text.split(",", undefined).length - 1;
}
