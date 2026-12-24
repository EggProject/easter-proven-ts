import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { Effect } from "effect";
export function price(): Effect.Effect<PositiveOrZeroNumber> {
  return Effect.gen(function* (): Effect.gen.Return<PositiveOrZeroNumber> {
    const value = yield* Effect.succeed(1);
    return value;
  });
}
