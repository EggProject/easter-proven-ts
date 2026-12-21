import type { NonNegative } from "@easter-proven-ts/types";

type Chosen<Flag> = Flag extends true ? NonNegative : string;

export function chosen(): Chosen<true> {
  return -1;
}
