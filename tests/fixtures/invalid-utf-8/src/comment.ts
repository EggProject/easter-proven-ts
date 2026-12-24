import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The test checks a copy of this file that holds the bytes a marker in double
// braces names. No file of the repository holds bytes that are not valid UTF-8.
// caf{{E9}}
export function one(): PositiveOrZeroNumber {
  return 1;
}
