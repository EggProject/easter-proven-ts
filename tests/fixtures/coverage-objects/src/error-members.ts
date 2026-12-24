import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function reason(): NonEmptyString {
  const error = new RangeError("negative", { cause: 1 });
  return error.message + error.name + error.toString() + String(error.cause);
}
export function tested(): PositiveOrZeroNumber {
  return Error.isError(new Error("negative")) ? 1 : -1;
}
