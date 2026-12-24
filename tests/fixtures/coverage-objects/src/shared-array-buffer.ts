import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sized(): PositiveOrZeroNumber {
  const buffer = new SharedArrayBuffer(8, { maxByteLength: 16 });
  buffer.grow(16);
  return buffer.growable ? buffer.byteLength + buffer.maxByteLength + buffer.slice(0).byteLength : 0;
}
