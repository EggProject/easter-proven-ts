import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function integers(): PositiveOrZeroNumber {
  const view = new DataView(new ArrayBuffer(8));
  view.setInt8(0, 1);
  view.setUint8(0, 1);
  view.setInt16(0, 1);
  view.setUint16(0, 1);
  view.setInt32(0, 1);
  view.setUint32(0, 1);
  return view.getInt8(0) + view.getUint8(0) + view.getInt16(0) + view.getUint16(0) + view.getInt32(0) + view.getUint32(0);
}
export function floats(): PositiveOrZeroNumber {
  const view = new DataView(new ArrayBuffer(8));
  view.setFloat16(0, 1);
  view.setFloat32(0, 1);
  view.setFloat64(0, 1);
  return view.getFloat64(0) + Math.abs(view.getFloat32(0)) + Math.abs(view.getFloat16(0));
}
export function large(): PositiveOrZeroNumber {
  const view = new DataView(new ArrayBuffer(8));
  view.setBigInt64(0, 1n);
  view.setBigUint64(0, 1n);
  return view.getBigInt64(0) === 1n && view.getBigUint64(0) === 1n ? view.buffer.byteLength + view.byteLength + view.byteOffset : -1;
}
