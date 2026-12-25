import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function knownText(): PositiveOrZeroNumber {
  const parts = "a,b,cc,d,e,f".split(",");
  const third = parts[2];
  return third === undefined ? -1 : parts.length - 6 + third.length - 2;
}
export function knownTextWrong(): PositiveOrZeroNumber {
  return "a,b,cc,d,e,f".split(",").length - 7;
}
export function knownTextWithLimit(): PositiveOrZeroNumber {
  return "a--b--".split("--", 2).length - 2;
}
export function knownTextWithLimitWrong(): PositiveOrZeroNumber {
  return "a--b--".split("--", 2).length - 3;
}
export function escapedText(): PositiveOrZeroNumber {
  return 'x"y'.split('"').length === 2 && "\\u{61}b".split("b")[0] === "\\u{61}"
    ? 1
    : -1;
}
export function surrogates(): PositiveOrZeroNumber {
  return "a😀".split("").length - 3;
}
export function surrogatesWrong(): PositiveOrZeroNumber {
  return "a😀".split("").length - 4;
}
export function units(text: string): PositiveOrZeroNumber {
  const second = text.split("")[1];
  return second === undefined ? 0 : second.length - 1;
}
export function unitsWrong(text: string): PositiveOrZeroNumber {
  const second = text.split("")[1];
  return second === undefined ? 0 : second.length - 2;
}
export function firstUnits(text: string): PositiveOrZeroNumber {
  return text.split("", 3).length > 3 ? -1 : 1;
}
export function firstUnitsWrong(text: string): PositiveOrZeroNumber {
  return text.split("", 3).length === 3 ? -1 : 1;
}
export function behindLastPart(): PositiveOrZeroNumber {
  return "a,b".split(",")[5] === undefined ? 1 : -1;
}
export function behindLastPartWrong(): PositiveOrZeroNumber {
  return "a,b".split(",")[5] === undefined ? -1 : 1;
}
export function patternBehindLastPartWrong(): PositiveOrZeroNumber {
  const [, second] = "x".split(",");
  return second === undefined ? -1 : 1;
}
