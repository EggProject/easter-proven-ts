import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function finished(run: () => void): PositiveOrZeroNumber {
  let count = -1;
  try {
    run();
  } finally {
    count = 1;
  }
  return count;
}
export function finishedWrong(run: () => void): PositiveOrZeroNumber {
  let count = 1;
  try {
    run();
  } finally {
    count = -1;
  }
  return count;
}
