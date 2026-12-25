import type { NonEmptyString } from "@easter-proven-ts/types";

export function raw(name: string): NonEmptyString {
  return String.raw`Hello ${name}`;
}

export function rawEscape(): NonEmptyString {
  return String.raw`\u{0}`.length === 5 ? "raw" : "";
}

export function rawWrong(name: string): NonEmptyString {
  return String.raw`${name}`;
}
