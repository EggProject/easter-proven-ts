import type { NonEmptyString } from "@easter-proven-ts/types";

export function titleOf(text: string): NonEmptyString {
  if (text) {
    return text;
  }
  return "untitled";
}
