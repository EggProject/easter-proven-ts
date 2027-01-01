import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Shown {
  readonly name: string;
}
// A write under a name that is not known, to a table that a function gets.
export function put(table: Record<string, () => void>, key: string, run: () => void): void {
  table[key] = run;
}
export function read(text: string): Shown {
  return JSON.parse(text) as Shown;
}
