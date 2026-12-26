import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
const handlers: Record<string, (value: number) => number> = {
  double: (value: number): number => value * 2,
  half: (value: number): number => value / 2,
};
export function handled(name: string, value: number): number {
  return handlers[name]!(value) + handlers["half"]!(value);
}
