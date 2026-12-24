import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function executed(name: string): PositiveOrZeroNumber {
  const found = /a/u.exec(name);
  return found === null ? 0 : found.index;
}
export function matched(name: string): PositiveOrZeroNumber {
  const found = name.match(/a/u);
  return found === null ? 0 : found.length;
}
export function matchedAll(name: string): PositiveOrZeroNumber {
  return [...name.matchAll(/a/gu)].length;
}
