import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const bytes = new Uint8Array([1, 2]);
export function mapped(): PositiveOrZeroNumber {
  return bytes.map((byte: number): number => byte)[0] ?? 0;
}
export function filtered(): PositiveOrZeroNumber {
  return bytes.filter((byte: number): boolean => byte > 1)[0] ?? 0;
}
export function part(): PositiveOrZeroNumber {
  return bytes.slice(1)[0] ?? 0;
}
export function reversed(): PositiveOrZeroNumber {
  return bytes.toReversed()[0] ?? 0;
}
export function sorted(): PositiveOrZeroNumber {
  return bytes.toSorted()[0] ?? 0;
}
export function replaced(): PositiveOrZeroNumber {
  return bytes.with(0, 3)[0] ?? 0;
}
