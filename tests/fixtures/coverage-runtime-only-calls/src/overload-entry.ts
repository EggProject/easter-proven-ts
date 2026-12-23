import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function size(value: PositiveOrZeroNumber): number;
export function size(value: string): number;
export function size(value: PositiveOrZeroNumber | string): number {
  return typeof value === "string" ? value.length : value;
}
