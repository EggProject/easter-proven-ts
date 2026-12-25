import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function otherCharacter(name: string, start: number, end: number): PositiveOrZeroNumber {
  return name === "abc" && name.slice(start, end) === "x" ? -1 : 1;
}
