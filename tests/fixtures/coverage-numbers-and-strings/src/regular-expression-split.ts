import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function split(): PositiveOrZeroNumber {
  return /a/u[Symbol.split]("bab").length > 1 ? 1 : -1;
}
