import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function* naturals(): Generator<PositiveOrZeroNumber> {
  yield 1;
}

export function firstNatural(): PositiveOrZeroNumber {
  return naturals().next().value ?? 0;
}

export function* negativesWrong(): Generator<PositiveOrZeroNumber> {
  yield -1;
}
