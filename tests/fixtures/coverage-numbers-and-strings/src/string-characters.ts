import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function character(): NonEmptyString {
  return "tea".charAt(0) + ("tea".at(0) ?? "none");
}
export function code(): PositiveOrZeroNumber {
  return "tea".charCodeAt(0);
}
export function point(): PositiveOrZeroNumber {
  const found = "tea".codePointAt(0);
  return found === undefined ? 0 : found;
}
