import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const lowestPrice: PositiveOrZeroNumber = 1;
export function lowest(): typeof lowestPrice {
  return 1;
}

export function lowestWrong(): typeof lowestPrice {
  return -1;
}

interface Box<Value> {
  readonly value: Value;
  readonly before?: Value;
}
export function same(box: Box<PositiveOrZeroNumber>): typeof box.value {
  return box.value;
}

export function sameWrong(box: Box<PositiveOrZeroNumber>): typeof box.value {
  return -box.value;
}

export function before(box: Box<PositiveOrZeroNumber>): typeof box.before {
  return undefined;
}
