import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function literals(): PositiveOrZeroNumber {
  return 0xff + 0b11 + 0o17 + 1_000 + 1.5e2 + 0.5 - 1_423.5;
}
export function literalsWrong(): PositiveOrZeroNumber {
  return 0xff + 0b11 + 0o17 + 1_000 + 1.5e2 + 0.5 - 1_424;
}
