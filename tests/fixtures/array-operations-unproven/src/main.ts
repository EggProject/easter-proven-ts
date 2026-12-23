import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// A callback the prover does not inline: the obligation is CP200, never a
// silent pass. reduce and sort are modelled (see the folds fixtures).

export function firstWhenAllValid(values: readonly number[]): PositiveOrZeroNumber {
  const isValid = (value: number): boolean => {
    const finite = Number.isFinite(value);
    return finite && value >= 0;
  };
  if (values.length > 0 && values.every(isValid)) {
    return values[0];
  }
  return 0;
}
