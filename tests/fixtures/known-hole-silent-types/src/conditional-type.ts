import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Chosen<Flag> = Flag extends true ? PositiveOrZeroNumber : string;

export function chosen(): Chosen<true> {
  return -1;
}
