import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const bytes = new Uint8Array([1, 2]);
export function filled(): PositiveOrZeroNumber {
  return bytes.fill(1)[0] ?? 0;
}
export function moved(): PositiveOrZeroNumber {
  return bytes.copyWithin(0, 1)[0] ?? 0;
}
export function reversed(): PositiveOrZeroNumber {
  return bytes.reverse()[0] ?? 0;
}
export function sorted(): PositiveOrZeroNumber {
  return bytes.sort()[0] ?? 0;
}
