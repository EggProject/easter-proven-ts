import type { NonEmptyString } from "@easter-proven-ts/types";

export function printed(): NonEmptyString {
  const date = new Date(5);
  return date.toISOString() + date.toJSON() + date.toUTCString() + date.toDateString() + date.toTimeString() + date.toString();
}
export function localized(): NonEmptyString {
  const date = new Date(5);
  return date.toLocaleString() + date.toLocaleDateString() + date.toLocaleTimeString();
}
