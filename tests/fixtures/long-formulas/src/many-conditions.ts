import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function count(first: number): PositiveOrZeroNumber {
  let total: number = 0;
  if (first > 0) { total = total + 1; }
  if (first > 1) { total = total + 1; }
  if (first > 2) { total = total + 1; }
  if (first > 3) { total = total + 1; }
  if (first > 4) { total = total + 1; }
  if (first > 5) { total = total + 1; }
  if (first > 6) { total = total + 1; }
  if (first > 7) { total = total + 1; }
  if (first > 8) { total = total + 1; }
  if (first > 9) { total = total + 1; }
  if (first > 10) { total = total + 1; }
  if (first > 11) { total = total + 1; }
  if (first > 12) { total = total + 1; }
  if (first > 13) { total = total + 1; }
  if (first > 14) { total = total + 1; }
  if (first > 15) { total = total + 1; }
  if (first > 16) { total = total + 1; }
  if (first > 17) { total = total + 1; }
  if (first > 18) { total = total + 1; }
  if (first > 19) { total = total + 1; }
  return total >= 0 ? total : 0;
}

export function largestWrong(seed: PositiveOrZeroNumber, first: number): PositiveOrZeroNumber {
  let result: number = seed;
  result = Math.max(result, first - 0);
  result = Math.max(result, first - 1);
  result = Math.max(result, first - 2);
  result = Math.max(result, first - 3);
  result = Math.max(result, first - 4);
  result = Math.max(result, first - 5);
  result = Math.max(result, first - 6);
  return result;
}
