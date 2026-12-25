import type { NonEmptyString } from "@easter-proven-ts/types";

export function trimmed(name: NonEmptyString): NonEmptyString {
  const result = name.trim();
  return result.length > 0 ? result : "unnamed";
}

export function trimmedUnchecked(name: NonEmptyString): NonEmptyString {
  return ("x" + name).trim();
}

export function trimmedWrong(name: NonEmptyString): NonEmptyString {
  return name.trim();
}
