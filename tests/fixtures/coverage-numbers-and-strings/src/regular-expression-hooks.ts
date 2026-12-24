import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function matched(): PositiveOrZeroNumber {
  return /a/u[Symbol.match]("a")?.length ?? 0;
}
export function matchedAll(): PositiveOrZeroNumber {
  return [.../a/gu[Symbol.matchAll]("a")].length;
}
export function replaced(): NonEmptyString {
  return /a/u[Symbol.replace]("a", "b");
}
export function found(): PositiveOrZeroNumber {
  return /a/u[Symbol.search]("a");
}
export function split(): PositiveOrZeroNumber {
  return /a/u[Symbol.split]("bab").length > 1 ? 1 : -1;
}
