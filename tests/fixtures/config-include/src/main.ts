import type { NonNegative } from "@easter-proven-ts/types";
import { imported } from "./imported";

export function reduced(paid: NonNegative): NonNegative {
  return imported(paid);
}
