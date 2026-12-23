import type { NonNegative } from "@easter-proven-ts/types";

export function isAdult(age: NonNegative): boolean {
  if (age > 150) {
    throw new RangeError("age above 150");
  }
  return age >= 18;
}
