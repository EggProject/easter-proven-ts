import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { Effect } from "effect";
export function price(): Effect.Effect<PositiveOrZeroNumber> {
  return Effect.succeed(1);
}
