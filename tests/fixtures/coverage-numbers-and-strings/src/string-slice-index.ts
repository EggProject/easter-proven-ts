import type { NonEmptyString, PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function partFrom(name: NonEmptyString, start: PositiveOrZeroNumber): NonEmptyString {
  return start < name.length ? name.slice(start) : "none";
}

export function partFromWrong(name: NonEmptyString, start: PositiveOrZeroNumber): NonEmptyString {
  return name.slice(start);
}

export function missing(name: string, end: PositiveOrZeroInteger): PositiveOrZeroNumber {
  return end - name.slice(0, end).length;
}

export function missingWrong(name: string, end: number): PositiveOrZeroNumber {
  return end - name.slice(0, end).length;
}

export function cutOff(name: string, start: number, end: number): PositiveOrZeroNumber {
  return name.length - name.slice(start, end).length;
}

export function twoCharacters(name: string, start: number, end: number): PositiveOrZeroNumber {
  return start === 1 && end === 3 && name.length > 5 ? name.slice(start, end).length - 2 : 0;
}

export function wholeName(name: string, start: number): PositiveOrZeroNumber {
  const rest = name.slice(start);
  return rest.length === name.length && rest !== name ? -1 : 1;
}
