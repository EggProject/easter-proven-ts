import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function speciesArray(): PositiveOrZeroNumber {
  return Array[Symbol.species] === Array ? 1 : -1;
}
export function speciesMap(): PositiveOrZeroNumber {
  return Map[Symbol.species] === Map ? 1 : -1;
}
export function speciesSet(): PositiveOrZeroNumber {
  return Set[Symbol.species] === Set ? 1 : -1;
}
export function speciesPromise(): PositiveOrZeroNumber {
  return Promise[Symbol.species] === Promise ? 1 : -1;
}
export function speciesRegExp(): PositiveOrZeroNumber {
  return RegExp[Symbol.species] === RegExp ? 1 : -1;
}
export function speciesArrayBuffer(): PositiveOrZeroNumber {
  return ArrayBuffer[Symbol.species] === ArrayBuffer ? 1 : -1;
}
