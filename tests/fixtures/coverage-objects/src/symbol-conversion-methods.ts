import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function same(key: symbol): PositiveOrZeroNumber {
  return key[Symbol.toPrimitive]("string") === key ? 1 : -1;
}
export function tested(value: object): PositiveOrZeroNumber {
  return Object[Symbol.hasInstance](value) ? 1 : -1;
}
export function hidden(): PositiveOrZeroNumber {
  return [][Symbol.unscopables].at === true ? 1 : -1;
}
