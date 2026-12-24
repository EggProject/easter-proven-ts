import type { NonEmptyString } from "@easter-proven-ts/types";

export function label(name: string): NonEmptyString {
  return "item " + name;
}
export function labelWrong(name: string): NonEmptyString {
  return "" + name;
}
