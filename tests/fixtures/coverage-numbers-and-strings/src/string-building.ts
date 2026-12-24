import type { NonEmptyString } from "@easter-proven-ts/types";

export function joined(name: string): NonEmptyString {
  return "tea".concat(name);
}
export function repeated(): NonEmptyString {
  return "tea".repeat(2);
}
export function padded(name: string): NonEmptyString {
  return name.padEnd(3, "x");
}
