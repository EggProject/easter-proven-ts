import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function truthy(start: PositiveOrZeroInteger): number {
  let value: number = Math.min(start, 100);
  while (value) {
    value--;
  }
  return value;
}
export const probe = (): unknown => truthy(4);
