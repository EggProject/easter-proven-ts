import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function named(): NonEmptyString {
  const item = { [Symbol.toStringTag]: "Item" };
  return String(item);
}
export function spread(): PositiveOrZeroNumber {
  const list = { 0: 1, [Symbol.isConcatSpreadable]: true, length: 1 };
  return ([] as unknown[]).concat(list).length;
}
export function hooked(): PositiveOrZeroNumber {
  const hooks = [Symbol.match, Symbol.matchAll, Symbol.replace, Symbol.search, Symbol.split, Symbol.species, Symbol.unscopables, Symbol.asyncIterator, Symbol.dispose, Symbol.asyncDispose];
  return new Set(hooks).size;
}
