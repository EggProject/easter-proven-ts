import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): number {
  return structuredClone<PositiveOrZeroNumber>(-1);
}

export function settled(): Promise<number> {
  return Promise.resolve<PositiveOrZeroNumber>(-1);
}

export function arrayOf(): readonly number[] {
  return Array.of<PositiveOrZeroNumber>(-1);
}

export function arrayFrom(): readonly number[] {
  return Array.from<PositiveOrZeroNumber>([-1]);
}

export function newArray(): readonly number[] {
  return new Array<PositiveOrZeroNumber>(-1, -2);
}
