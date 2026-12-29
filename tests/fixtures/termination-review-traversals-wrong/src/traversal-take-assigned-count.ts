import type { PositiveInteger } from "@easter-proven-ts/types";
function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(count: PositiveInteger): number[] {
  let limit: number = count;
  limit = Number.POSITIVE_INFINITY;
  return ones().take(limit).toArray();
}
