import type { NonNegative } from "@easter-proven-ts/types";

export function keyCount(record: { readonly first: number; readonly second: number }): NonNegative {
  return Object.keys(record).length;
}

export function keyCountWrong(record: { readonly first: number; readonly second: number }): NonNegative {
  return Object.keys(record).length - 1;
}
