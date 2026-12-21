import type { Percent } from "@easter-proven-ts/types";

export function chance(): Percent {
  return Math.random() * 100;
}
