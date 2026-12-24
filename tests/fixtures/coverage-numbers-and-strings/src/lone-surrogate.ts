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
