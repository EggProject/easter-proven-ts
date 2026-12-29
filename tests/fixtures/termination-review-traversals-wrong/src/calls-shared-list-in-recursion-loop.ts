import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";
const shared: number[] = [1];
function* read(list: readonly number[], depth: PositiveOrZeroInteger): Generator<number, void> {
  for (const x of list) {
    yield x;
  }
  if (depth > 0) {
    for (const y of read(shared, depth - 1)) {
      yield y;
    }
  }
}
export function run(): void {
  for (const x of read([1], 1)) {
    shared.push(x);
  }
}
