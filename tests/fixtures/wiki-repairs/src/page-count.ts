import type { PositiveInteger, PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function pageCount(rows: PositiveOrZeroInteger, size: PositiveInteger): number {
  let pages = 0;
  for (let row = 0; row < rows; row += size) {
    pages += 1;
  }
  return pages;
}
