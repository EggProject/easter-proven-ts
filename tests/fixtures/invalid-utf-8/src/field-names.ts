import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The test checks a copy of this file that holds the bytes a marker in double
// braces names. No file of the repository holds bytes that are not valid UTF-8.
// U+FFFD (�) is a valid character: the error names the byte after it.
export function readFirst(): PositiveOrZeroNumber {
  const record = { "{{FF}}": 1, "{{FE}}": -1 };
  return record["{{FF}}"];
}
