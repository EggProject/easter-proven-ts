import type { NonEmptyString } from "@easter-proven-ts/types";

export function first(name: NonEmptyString): string {
  const character: string | undefined = name[0];
  return character === undefined ? "none" : character;
}
export function firstOf(name: NonEmptyString): NonEmptyString {
  const character: string | undefined = name[0];
  return character === undefined ? "none" : character;
}
