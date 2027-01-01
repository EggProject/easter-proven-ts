import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function tried(run: () => void): PositiveOrZeroNumber {
  let count = -1;
  try {
    count = 0;
    run();
    count = 1;
  } catch {
    return count;
  }
  return count;
}
export function triedWrong(run: () => void): PositiveOrZeroNumber {
  let count = 1;
  try {
    run();
    count = -1;
  } catch {
    return 0;
  }
  return count;
}
