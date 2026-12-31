import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Low {
  [position: number]: 1;
}
export function asPlain(target: { 0: number }): void {
  Object.defineProperty(target, "0", { value: 5 });
}
export function use(low: Low): 1 | undefined {
  const one: { 0: 1 } = { 0: 1 };
  asPlain(one);
  return low[0];
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
