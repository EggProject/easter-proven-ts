import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function* prices(): Generator<number, PositiveOrZeroNumber, PositiveOrZeroNumber> {
  const received = yield 1;
  return received;
}
export function sent(): number {
  const source = prices();
  source.next(1);
  return source.next(-1).value;
}
