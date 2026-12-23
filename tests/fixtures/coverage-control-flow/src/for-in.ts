import type { NonNegative } from "@easter-proven-ts/types";

export function keyCount(record: { readonly first: number }): NonNegative {
  let count = 0;
  for (const key in record) {
    if (key !== "") {
      count = count + 1;
    }
  }
  return count;
}
