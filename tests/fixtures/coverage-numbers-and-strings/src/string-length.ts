import type {
  NonEmptyString,
  PositiveInteger,
  PositiveNumber,
  PositiveOrZeroInteger,
  PositiveOrZeroNumber,
} from "@easter-proven-ts/types";

export function characterCount(text: string): PositiveOrZeroNumber {
  return text.length;
}

export function size(text: string): PositiveOrZeroInteger {
  return text.length;
}

export function nextPosition(text: string): PositiveNumber {
  return text.length + 1;
}

export function shortSize(text: string): PositiveOrZeroInteger {
  const count = text.length;
  return count < 10 ? count : 0;
}

export function nameLength(item: { readonly name: string }): PositiveOrZeroNumber {
  return item.name.length;
}

export function firstLength(names: readonly string[]): PositiveOrZeroNumber {
  const first = names[0];
  return first === undefined ? 0 : first.length;
}

export function labelLength(label: NonEmptyString): PositiveOrZeroNumber {
  return label.length;
}

export function joinedLength(left: string, right: string): PositiveOrZeroNumber {
  return (left + right).length;
}

export function longerBy(left: string, right: string): PositiveOrZeroNumber {
  const difference = left.length - right.length;
  return difference >= 0 ? difference : 0;
}

export function countWrong(text: string): PositiveOrZeroNumber {
  return text.length - 1;
}

export function differenceWrong(left: string, right: string): PositiveOrZeroNumber {
  return left.length - right.length;
}

export function joinedWrong(left: string, right: string): PositiveNumber {
  return (left + right).length;
}

export function nextIndexWrong(text: string): PositiveInteger {
  return text.length + 1;
}

export function nextIndex(text: string): PositiveInteger {
  return Math.min(text.length, 1000) + 1;
}
