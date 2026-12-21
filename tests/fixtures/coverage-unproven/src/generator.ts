import type { NonNegative } from "@easter-proven-ts/types";

function* naturals(): Generator<NonNegative> {
  yield 1;
}

export function firstNatural(): NonNegative {
  return naturals().next().value ?? 0;
}

export function* negativesWrong(): Generator<NonNegative> {
  yield -1;
}
