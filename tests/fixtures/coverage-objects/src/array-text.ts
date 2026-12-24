import type { NonEmptyString } from "@easter-proven-ts/types";

export function joined(): NonEmptyString {
  return ["tea", "milk"].join(", ") + ["tea"].toString() + ["tea"].toLocaleString();
}
