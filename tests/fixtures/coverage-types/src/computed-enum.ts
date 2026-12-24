import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

enum Size {
  Base = "tea".length,
}
export function base(): PositiveOrZeroNumber {
  return Size.Base;
}
