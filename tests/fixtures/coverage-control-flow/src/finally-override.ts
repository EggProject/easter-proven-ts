import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function settled(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  try {
    return amount;
  } finally {
    console.log("settled");
  }
}

export function settledWrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  try {
    return amount;
  } finally {
    return -1;
  }
}
