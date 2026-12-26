import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function* numbers(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function generatorSpread(): PositiveOrZeroNumber {
  const all = [...numbers()];
  return 1;
}
