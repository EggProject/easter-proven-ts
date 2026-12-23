import type { NonEmptyString } from "@easter-proven-ts/types";

export function raw(name: string): NonEmptyString {
  return String.raw`Hello ${name}`;
}
