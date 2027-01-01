import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function ofSlice(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.slice().length === prices.length ? 1 : -1;
}
export function ofConcat(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.concat([1]).length - 1;
}
export function ofFlat(): PositiveOrZeroNumber {
  return [[1], [2]].flat().length - 2;
}
export function ofFlatMap(): PositiveOrZeroNumber {
  return [1, 2].flatMap((price: number): number[] => [price]).length - 2;
}
export function ofFilter(): PositiveOrZeroNumber {
  return [1, 2].filter((price: number): boolean => price > 0).length - 2;
}
export function ofToReversed(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.toReversed().length === prices.length ? 1 : -1;
}
export function ofToSpliced(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.toSpliced(0, 0, 1).length === prices.length + 1 ? 1 : -1;
}
export function ofWith(): PositiveOrZeroNumber {
  return [1, 2].with(0, 1).length - 2;
}
export function ofArrayOf(): PositiveOrZeroNumber {
  return Array.of(1, 2).length - 2;
}
export function ofArrayCall(): PositiveOrZeroNumber {
  return Array<number>(3).length - 3;
}
export function ofArrayFrom(prices: readonly number[]): PositiveOrZeroNumber {
  return Array.from(prices).length === prices.length ? 1 : -1;
}
export function ofObjectKeys(): PositiveOrZeroNumber {
  return Object.keys({ price: 1 }).length - 1;
}
export function ofObjectValues(): PositiveOrZeroNumber {
  return Object.values({ price: 1 }).length - 1;
}
export function ofObjectEntries(): PositiveOrZeroNumber {
  return Object.entries({ price: 1 }).length - 1;
}
export function ofReflectOwnKeys(): PositiveOrZeroNumber {
  return Reflect.ownKeys({ price: 1 }).length - 1;
}
export function ofToArray(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.values().toArray().length === prices.length ? 1 : -1;
}
export function ofSplice(): PositiveOrZeroNumber {
  return [1, 2].splice(0, 1).length - 1;
}
export function ofFormatToParts(): PositiveOrZeroNumber {
  return new Intl.NumberFormat("en").formatToParts(1).length > 0 ? 1 : -1;
}
export function ofCanonicalLocales(): PositiveOrZeroNumber {
  return Intl.getCanonicalLocales("en").length - 1;
}
