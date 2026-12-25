import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function copiedWrong(
  rows: readonly (readonly number[])[],
): PositiveOrZeroNumber {
  const copies = rows.map((row: readonly number[]): readonly number[] =>
    row["map"]((value: number): number => value),
  );
  const first = copies[0];
  return first === undefined ? 0 : first.length - 1;
}
