import type { NonEmptyString } from "@easter-proven-ts/types";

export function titleOf(text: string): NonEmptyString {
  if (text.length > 0) {
    return text;
  }
  return "untitled";
}
