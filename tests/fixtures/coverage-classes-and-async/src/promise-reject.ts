import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): Promise<PositiveOrZeroNumber> {
  return Promise.reject(new Error("missing"));
}
