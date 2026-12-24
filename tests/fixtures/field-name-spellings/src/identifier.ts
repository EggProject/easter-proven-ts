import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Letters {
  "\uD835\
\uDCB3": PositiveOrZeroNumber;
  𝒳: number;
}

export function letters(value: Letters): boolean {
  return value.𝒳 === 1;
}
