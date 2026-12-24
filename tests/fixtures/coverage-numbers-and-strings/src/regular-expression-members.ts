import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function flagged(): PositiveOrZeroNumber {
  const pattern = new RegExp("a", "dgimsuy");
  return pattern.global && pattern.ignoreCase && pattern.multiline && pattern.sticky && pattern.unicode && pattern.dotAll && pattern.hasIndices && !pattern.unicodeSets ? 1 : -1;
}
export function described(): NonEmptyString {
  return /a/u.source + /a/u.flags + /a/u.toString();
}
export function started(): PositiveOrZeroNumber {
  return /a/gu.lastIndex;
}
export function escaped(): NonEmptyString {
  return RegExp.escape("a");
}
