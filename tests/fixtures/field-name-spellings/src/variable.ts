import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Letter {
  readonly "\uD835\
\uDCB4": PositiveOrZeroNumber;
}

export function letter(value: Letter): PositiveOrZeroNumber {
  const 𝒴: PositiveOrZeroNumber = 1;
  return value === undefined ? 0 : 𝒴;
}
