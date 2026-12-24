import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sameText(): PositiveOrZeroNumber {
  const character: string = "\u{30000}";
  return character === "\\u{30000}" ? 1 : -1;
}

export function lengthOfCharacter(): PositiveOrZeroNumber {
  const character: string = "\u{30000}";
  return character.length === 9 ? 1 : -1;
}
