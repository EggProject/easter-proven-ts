import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Source<out Value> {
  readonly read: () => Value;
}
export function amount(source: Source<PositiveOrZeroNumber>): PositiveOrZeroNumber {
  return source.read();
}
