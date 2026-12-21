import type { NonNegative } from "@easter-proven-ts/types";

export function size(value: NonNegative): number;
export function size(value: string): number;
export function size(value: NonNegative | string): number {
  return typeof value === "string" ? value.length : value;
}
