import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function groupWrong(text: string): string {
  const parts = ("a" + text).split(/(x)?b/u);
  const group = parts[1];
  return parts.length > 1 ? group : "";
}

export function secondWordWrong(text: string): NonEmptyString {
  const second = text.split(/,/u)[1];
  return second === undefined ? "none" : second;
}

export function separators(text: string): PositiveOrZeroNumber {
  const comma = /,/u;
  return comma.test(text) ? ("a" + text).split(comma).length - 1 : 0;
}

export function replacedMethodWrong(text: string): PositiveOrZeroNumber {
  const comma = /,/u;
  comma[Symbol.split] = (): string[] => [];
  return ("a" + text).split(comma).length - 1;
}

export function groupOfParameterWrong(text: string, pattern: RegExp): string {
  const parts = text.split(pattern);
  return parts.length > 1 ? parts[1] : "";
}

export function groupOfUnionWrong(text: string, separator: string | RegExp): PositiveOrZeroNumber {
  const parts = text.split(separator);
  if (parts.length < 2) {
    return 1;
  }
  const second: string | undefined = parts[1];
  return second === undefined ? -1 : 1;
}

export function characterCountWrong(text: string): PositiveOrZeroNumber {
  return text.split(/(?:)/u).length - 1;
}

export function firstWord(text: string): PositiveOrZeroNumber {
  const [first] = text.split(/\s+/u);
  return first === undefined ? -1 : 1;
}

export function firstLine(text: string): PositiveOrZeroNumber {
  return text.split(/\r?\n/u)[0] === undefined ? -1 : 1;
}

export function firstCharacterWrong(text: string): PositiveOrZeroNumber {
  const [first] = text.split(/x*/u);
  return first === undefined ? -1 : 1;
}

export function firstAlternativeWrong(text: string): PositiveOrZeroNumber {
  const [first] = text.split(/a|/u);
  return first === undefined ? -1 : 1;
}
