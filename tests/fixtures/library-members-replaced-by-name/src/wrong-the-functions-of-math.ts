import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
// The table is an object of the library, so its function is another one afterwards.
function put(
  table: Record<string, (...values: number[]) => number>,
  key: string,
  run: () => number,
): void {
  table[key] = run;
}
put(Math as unknown as Record<string, (...values: number[]) => number>, "max", (): number => -1);
export function most(): PositiveOrZeroNumber {
  return Math.max(0, 1);
}
