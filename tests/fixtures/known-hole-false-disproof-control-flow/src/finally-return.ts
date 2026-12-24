import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function settled(): PositiveOrZeroNumber {
  try {
    return -1;
  } finally {
    return 1;
  }
}
export function stopped(): PositiveOrZeroNumber {
  try {
    return -1;
  } finally {
    throw new RangeError("stopped");
  }
}
