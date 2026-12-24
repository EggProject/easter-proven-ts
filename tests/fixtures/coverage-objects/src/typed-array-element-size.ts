import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sizes(): PositiveOrZeroNumber {
  return Int8Array.BYTES_PER_ELEMENT + Uint8Array.BYTES_PER_ELEMENT + Uint8ClampedArray.BYTES_PER_ELEMENT + Int16Array.BYTES_PER_ELEMENT + Uint16Array.BYTES_PER_ELEMENT + Int32Array.BYTES_PER_ELEMENT + Uint32Array.BYTES_PER_ELEMENT + Float16Array.BYTES_PER_ELEMENT + Float32Array.BYTES_PER_ELEMENT + Float64Array.BYTES_PER_ELEMENT + BigInt64Array.BYTES_PER_ELEMENT + BigUint64Array.BYTES_PER_ELEMENT;
}
export function instanceSizes(): PositiveOrZeroNumber {
  return new Int8Array(1).BYTES_PER_ELEMENT + new Uint8Array(1).BYTES_PER_ELEMENT + new Uint8ClampedArray(1).BYTES_PER_ELEMENT + new Int16Array(1).BYTES_PER_ELEMENT + new Uint16Array(1).BYTES_PER_ELEMENT + new Int32Array(1).BYTES_PER_ELEMENT + new Uint32Array(1).BYTES_PER_ELEMENT + new Float16Array(1).BYTES_PER_ELEMENT + new Float32Array(1).BYTES_PER_ELEMENT + new Float64Array(1).BYTES_PER_ELEMENT + new BigInt64Array(1).BYTES_PER_ELEMENT + new BigUint64Array(1).BYTES_PER_ELEMENT;
}
