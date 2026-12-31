import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function stored(): ReadonlyMap<string, number> {
  const prices = new Map<string, PositiveOrZeroNumber>();
  prices.set("tea", -1);
  return prices;
}

export function storedAtFirst(): ReadonlyMap<string, number> {
  return new Map<string, PositiveOrZeroNumber>([["tea", -1]]);
}

export function storedWhenAbsent(): number {
  const prices = new Map<string, PositiveOrZeroNumber>();
  return prices.getOrInsert("tea", -1);
}
export function counterpart(): ReadonlyMap<string, number> {
  const prices = new Map<string, PositiveOrZeroNumber>();
  prices.set("tea", 1);
  return prices;
}
