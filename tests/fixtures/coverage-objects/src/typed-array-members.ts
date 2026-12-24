import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function copied(): PositiveOrZeroNumber {
  const bytes = Uint8Array.from([1, 2]);
  bytes.set([3], 1);
  return bytes.length + bytes.byteLength + bytes.byteOffset + bytes.BYTES_PER_ELEMENT + bytes.subarray(1).length + Uint8Array.of(1).length;
}
