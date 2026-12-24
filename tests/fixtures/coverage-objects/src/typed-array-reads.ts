import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

const bytes = new Uint8Array([1, 2]);
export function atFirst(): PositiveOrZeroNumber {
  return bytes.at(0) ?? 0;
}
export function found(): PositiveOrZeroNumber {
  return bytes.find((byte: number): boolean => byte > 1) ?? 0;
}
export function foundLast(): PositiveOrZeroNumber {
  return bytes.findLast((byte: number): boolean => byte > 1) ?? 0;
}
export function position(): PositiveOrZeroNumber {
  return bytes.findIndex((byte: number): boolean => byte > 1) + 1;
}
export function lastPosition(): PositiveOrZeroNumber {
  return bytes.findLastIndex((byte: number): boolean => byte > 1) + 1;
}
export function index(): PositiveOrZeroNumber {
  return bytes.indexOf(1) + 1;
}
export function lastIndex(): PositiveOrZeroNumber {
  return bytes.lastIndexOf(1) + 1;
}
export function total(): PositiveOrZeroNumber {
  return bytes.reduce((sum: number, byte: number): number => Math.max(sum, byte), 0);
}
export function totalRight(): PositiveOrZeroNumber {
  return bytes.reduceRight((sum: number, byte: number): number => Math.max(sum, byte), 0);
}
export function all(): PositiveOrZeroNumber {
  return bytes.every((byte: number): boolean => byte >= 0) ? 1 : -1;
}
export function any(): PositiveOrZeroNumber {
  return bytes.some((byte: number): boolean => byte < 0) ? -1 : 1;
}
export function has(): PositiveOrZeroNumber {
  return bytes.includes(5) ? -1 : 1;
}
export function joined(): NonEmptyString {
  return bytes.join(",");
}
export function printed(): NonEmptyString {
  return bytes.toString();
}
export function localized(): NonEmptyString {
  return bytes.toLocaleString();
}
export function size(): PositiveOrZeroNumber {
  return bytes.buffer.byteLength;
}
