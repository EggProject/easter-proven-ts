import type { PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function remainingOfTwo(): PositiveInteger {
  const text: string = "\u{1F600}";
  return 2 - text.length;
}

export function remainingOfThree(): PositiveInteger {
  const text: string = "\u{1F600}";
  return 3 - text.length;
}

export function storedLengthOne(): number {
  const text: string = "\u{1F600}";
  const price: PositiveOrZeroNumber = text.length === 1 ? 1 : -1;
  return price;
}

export function storedLengthTwo(): number {
  const text: string = "\u{1F600}";
  const price: PositiveOrZeroNumber = text.length === 2 ? 1 : -1;
  return price;
}

export function negativeForLengthOne(text: string): PositiveOrZeroNumber {
  return text.length === 1 ? -1 : 1;
}

export function lengthLessTwo(): PositiveOrZeroNumber {
  return "\u{1F600}".length - 2;
}
