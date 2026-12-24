import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { Effect } from "effect";
export function price(): PositiveOrZeroNumber {
  return Effect.runSync(Effect.succeed(1));
}
