import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare function encodeURIComponent(text: string): PositiveOrZeroNumber;
export function price(): number {
  const result: PositiveOrZeroNumber = encodeURIComponent("tea");
  return result;
}
