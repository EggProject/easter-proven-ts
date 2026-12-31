import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function stored(key: object): number {
  const kept = new WeakMap<object, PositiveOrZeroNumber>();
  kept.set(key, -1);
  const found = kept.get(key);
  return found === undefined ? 0 : found;
}

export function storedAtFirst(key: object): number {
  const found = new WeakMap<object, PositiveOrZeroNumber>([[key, -1]]).get(key);
  return found === undefined ? 0 : found;
}
export function counterpart(key: object): number {
  const kept = new WeakMap<object, PositiveOrZeroNumber>([[key, 1]]);
  kept.set(key, 2);
  const found = kept.get(key);
  return found === undefined ? 0 : found;
}
