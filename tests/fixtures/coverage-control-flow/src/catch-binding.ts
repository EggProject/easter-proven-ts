import type { NonEmptyString } from "@easter-proven-ts/types";

export function reason(value: number): NonEmptyString {
  try {
    if (value < 0) {
      throw new RangeError("negative");
    }
    return "fine";
  } catch (error: unknown) {
    return error instanceof RangeError ? error.message : "unknown";
  }
}
