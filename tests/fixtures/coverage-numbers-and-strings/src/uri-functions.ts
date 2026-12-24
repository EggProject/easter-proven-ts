import type { NonEmptyString } from "@easter-proven-ts/types";

export function encoded(): NonEmptyString {
  return encodeURIComponent("tea") + encodeURI("tea");
}
export function decoded(): NonEmptyString {
  return decodeURIComponent("tea") + decodeURI("tea");
}
