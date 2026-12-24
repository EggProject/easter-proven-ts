import type { NonEmptyString } from "@easter-proven-ts/types";

export function lower(name: NonEmptyString): NonEmptyString {
  return name.toLowerCase() + name.toLocaleLowerCase();
}
export function upper(name: NonEmptyString): NonEmptyString {
  return name.toUpperCase() + name.toLocaleUpperCase();
}
