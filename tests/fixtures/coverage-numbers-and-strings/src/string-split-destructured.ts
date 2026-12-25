import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstOfText(text: string): PositiveOrZeroNumber {
  const [first] = text.split(",");
  return first === undefined ? -1 : 1;
}
export function secondAfterATest(text: string): PositiveOrZeroNumber {
  const [, second] = text.split(",");
  return second === undefined ? 1 : second.length;
}
export function knownParts(): PositiveOrZeroNumber {
  const [first, second] = "b,a".split(",");
  return first === "b" && second === "a" ? 1 : -1;
}
export function withADefault(text: string): PositiveOrZeroNumber {
  const [, second = "x"] = text.split(",");
  return second === undefined ? -1 : 1;
}
export function secondWrong(text: string): PositiveOrZeroNumber {
  const [, second] = text.split(",");
  return second === undefined ? -1 : 1;
}
export function knownPartWrong(): PositiveOrZeroNumber {
  const [first] = "b,a".split(",");
  return first === "b" ? -1 : 1;
}
export function assignedWrong(text: string): PositiveOrZeroNumber {
  let second: string | undefined = "";
  [, second] = text.split(",");
  return second === undefined ? -1 : 1;
}
export function ofAPresentText(text: string | undefined): PositiveOrZeroNumber {
  let first = "";
  const parts = text?.split(",");
  [first] = parts!;
  return first === undefined ? -1 : 1;
}
export function ofASortedTextWrong(text: string): PositiveOrZeroNumber {
  const [, second] = text.split(",").sort();
  return second === undefined ? -1 : 1;
}
