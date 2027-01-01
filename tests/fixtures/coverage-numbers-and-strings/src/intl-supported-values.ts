import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function supported(): PositiveOrZeroNumber {
  return Intl.supportedValuesOf("currency").length > 0 ? 1 : -1;
}
