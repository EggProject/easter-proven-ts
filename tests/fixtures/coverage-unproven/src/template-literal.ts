import type { NonEmptyString } from "@easter-proven-ts/types";

export function greeting(name: string): NonEmptyString {
  return `Hello ${name}`;
}
