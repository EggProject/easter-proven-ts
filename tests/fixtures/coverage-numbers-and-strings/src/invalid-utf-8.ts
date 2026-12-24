import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The test checks a copy of this file that holds the bytes a marker in double
// braces names. No file of the repository holds bytes that are not valid UTF-8.
export function readAsOneText(): PositiveOrZeroNumber {
  const first: string = "{{ED A0 80}}";
  const second: string = "{{ED A0 81}}";
  return first === second ? -1 : 1;
}
