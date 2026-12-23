import type { NonNegative } from "@easter-proven-ts/types";

export function settled(amount: NonNegative): NonNegative {
  try {
    return amount;
  } finally {
    console.log("settled");
  }
}

export function settledWrong(amount: NonNegative): NonNegative {
  try {
    return amount;
  } finally {
    return -1;
  }
}
