import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kinds(): PositiveOrZeroNumber {
  return (new Int8Array(1)[0] ?? 0) + (new Uint8ClampedArray(1)[0] ?? 0) + (new Int16Array(1)[0] ?? 0) + (new Uint16Array(1)[0] ?? 0) + (new Int32Array(1)[0] ?? 0) + (new Uint32Array(1)[0] ?? 0) + (new Float16Array(1)[0] ?? 0) + (new Float32Array(1)[0] ?? 0) + (new Float64Array(1)[0] ?? 0);
}
export function large(): PositiveOrZeroNumber {
  return new BigInt64Array(1)[0] === 0n && new BigUint64Array(1)[0] === 0n ? 1 : -1;
}
