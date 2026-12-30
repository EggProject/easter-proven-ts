import type { PositiveNumber } from "@easter-proven-ts/types";

interface Shelf<List extends readonly PositiveNumber[]> {
  readonly prices: List;
}

export function shelf(): Shelf<readonly number[]> {
  return { prices: [1, 2] };
}

export function kept(given: Shelf<readonly number[]>): Shelf<readonly number[]> {
  return given;
}

export function shelfWrong(): Shelf<readonly number[]> {
  return { prices: [1, -1] };
}
