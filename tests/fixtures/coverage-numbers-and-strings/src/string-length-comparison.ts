import type { NonEmptyString } from "@easter-proven-ts/types";

export function label(name: string): NonEmptyString {
  return name.length > 0 ? name : "none";
}
export function labelWrong(name: string): NonEmptyString {
  return name.length >= 0 ? name : "none";
}
