import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function pushed(text: string): PositiveOrZeroNumber {
  const parts = text.split(",");
  parts.push("last");
  return parts.length;
}
export function popped(text: string): PositiveOrZeroNumber {
  const parts = text.split(",");
  parts.pop();
  return parts.length;
}
export function poppedWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(",");
  parts.pop();
  return parts.length - 1;
}
