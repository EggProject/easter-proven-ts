import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sized(): PositiveOrZeroNumber {
  const buffer = new ArrayBuffer(8, { maxByteLength: 16 });
  buffer.resize(16);
  return buffer.resizable && !buffer.detached && ArrayBuffer.isView(new Uint8Array(buffer)) ? buffer.byteLength + buffer.maxByteLength + buffer.slice(0).byteLength : 0;
}
export function transferred(): PositiveOrZeroNumber {
  return new ArrayBuffer(8).transfer().byteLength + new ArrayBuffer(8).transferToFixedLength().byteLength;
}
