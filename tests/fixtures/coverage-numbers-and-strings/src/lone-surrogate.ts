import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function distinguished(): PositiveOrZeroNumber {
  const first: string = "\uD800";
  const second: string = "\uD801";
  return first === second ? -1 : 1;
}

export function confused(): PositiveOrZeroNumber {
  const first: string = "\uD800";
  const second: string = "\uD801";
  return first === second ? 1 : -1;
}

export function firstHalf(text: string): PositiveOrZeroNumber {
  return text === "\uD83D" ? -1 : 1;
}

interface Halves {
  readonly "half\uD83D": PositiveOrZeroNumber;
}

export function halfName(): Halves {
  return { "half\uD83D": -1 };
}

export function halfLength(): PositiveOrZeroNumber {
  return "\uD83D".length === 1 ? 1 : -1;
}
