import type { NonNegative } from "@easter-proven-ts/types";

export function unimported(paid: NonNegative): NonNegative {
  return paid - 1;
}
