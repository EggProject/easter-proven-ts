import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(): PositiveOrZeroNumber {
  return arguments.length;
}
