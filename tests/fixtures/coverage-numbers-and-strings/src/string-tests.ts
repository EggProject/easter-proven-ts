import type { NonEmptyString } from "@easter-proven-ts/types";

export function included(name: string): NonEmptyString {
  return name.includes("a") ? name : "a";
}
export function started(name: string): NonEmptyString {
  return name.startsWith("a") ? name : "a";
}
export function ended(name: string): NonEmptyString {
  return name.endsWith("a") ? name : "a";
}
