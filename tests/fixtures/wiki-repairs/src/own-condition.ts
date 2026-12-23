import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function isAdult(age: PositiveOrZeroNumber): boolean {
  if (age > 150) {
    throw new RangeError("age above 150");
  }
  return age >= 18;
}
