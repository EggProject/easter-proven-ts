import type { NonNegative } from "@easter-proven-ts/types";

export function imported(paid: NonNegative): NonNegative {
  return paid - 1;
}
