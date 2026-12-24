import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// This file holds bytes that are not valid UTF-8. An editor that saves it as
// UTF-8 replaces them, and then the expected error is missing.
// café
export function one(): PositiveOrZeroNumber {
  return 1;
}
