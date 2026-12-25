import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstPart(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u);
  return parts.length > 0 && parts[0] === undefined ? -1 : 1;
}
export function withoutAGroup(text: string): PositiveOrZeroNumber {
  const parts = text.split(/,/u);
  parts.push("x");
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
export function pushedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u);
  parts.push("x");
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
export function declaredWrong(text: string): PositiveOrZeroNumber {
  const parts: string[] = text.split(/(a)?,/u);
  parts.push("x");
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
export function spreadWrong(text: string): PositiveOrZeroNumber {
  const parts = [...text.split(/(a)?,/u)];
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
export function sortedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u).sort();
  return parts.length > 2 && parts[2] === undefined ? -1 : 1;
}
export function reversedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u).reverse();
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
export function slicedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u).slice(0);
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
export function concatenatedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u).concat(["b"]);
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
export function calledByNameWrong(text: string): PositiveOrZeroNumber {
  const parts = text["split"](/(a)?,/u);
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
export function ofAParameterWrong(text: string, pattern: RegExp): PositiveOrZeroNumber {
  const parts = text.split(pattern).slice(0);
  return parts.length > 2 && parts[1] === undefined ? -1 : 1;
}
export function restWrong(text: string): PositiveOrZeroNumber {
  const [, ...rest] = text.split(/(a)?,/u);
  return rest.length > 0 && rest[0] === undefined ? -1 : 1;
}
export function chosenWrong(text: string, first: boolean): PositiveOrZeroNumber {
  const parts = first ? text.split(/(a)?,/u) : [];
  return parts.length > 1 && parts[1] === undefined ? -1 : 1;
}
export function fallbackWrong(text: string | undefined): PositiveOrZeroNumber {
  const parts = text?.split(/(a)?,/u) ?? [];
  return parts.length > 1 && parts[1] === undefined ? -1 : 1;
}
export function chosenLength(text: string, first: boolean): PositiveOrZeroNumber {
  const parts = first ? text.split(/(a)?,/u) : [];
  return parts.length;
}
export function sortedAndPushedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u).sort();
  parts.push("x");
  return parts.length > 3 && parts[2] === undefined ? -1 : 1;
}
export function sortedCopyAndPushedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u).toSorted();
  parts.push("x");
  return parts.length > 3 && parts[2] === undefined ? -1 : 1;
}
export function filteredAndPushedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u).filter((part: string): boolean => part !== "q");
  parts.push("x");
  return parts.length > 3 && parts[1] === undefined ? -1 : 1;
}
export function mappedAndPushedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(/(a)?,/u).map((part: string): string => part);
  parts.push("x");
  return parts.length > 3 && parts[1] === undefined ? -1 : 1;
}
export function mappedWithoutAGroup(text: string): PositiveOrZeroNumber {
  const lengths = text.split(/,/u).map((part: string): number => part.length);
  lengths.push(1);
  const [first] = lengths;
  return first === undefined ? -1 : 1;
}
