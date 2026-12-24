import type { NonEmptyString } from "@easter-proven-ts/types";

enum Tier {
  Free = 0,
}
export function label(): NonEmptyString {
  return Tier[Tier.Free];
}
