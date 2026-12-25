// The value comes from JavaScript that a declaration file of the project describes.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "../declared/lowest";

export function described(): PositiveOrZeroNumber {
  return lowest();
}
