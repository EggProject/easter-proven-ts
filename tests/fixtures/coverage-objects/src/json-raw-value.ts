import type { NonEmptyString } from "@easter-proven-ts/types";

export function printed(): NonEmptyString {
  const raw: unknown = JSON.rawJSON("1");
  return JSON.isRawJSON(raw) ? "raw" : "";
}
