import type { NonEmptyString } from "@easter-proven-ts/types";

import manifest from "effect/package.json" with { type: "json" };
export function named(): NonEmptyString {
  return manifest.name;
}
