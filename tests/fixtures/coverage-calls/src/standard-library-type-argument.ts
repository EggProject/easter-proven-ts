import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): number {
  return structuredClone<PositiveOrZeroNumber>(1);
}

export function priceWrong(): number {
  return structuredClone<PositiveOrZeroNumber>(-1);
}

export function arrayOf(): readonly number[] {
  return Array.of<PositiveOrZeroNumber>(1);
}

export function arrayOfWrong(): readonly number[] {
  return Array.of<PositiveOrZeroNumber>(-1);
}
