import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function evaluated(source: string): PositiveOrZeroNumber {
  const evaluate = eval;
  return evaluate(source) as number;
}
