import type { NonNegative } from "@easter-proven-ts/types";

export function evaluated(source: string): NonNegative {
  const evaluate = eval;
  return evaluate(source) as number;
}
